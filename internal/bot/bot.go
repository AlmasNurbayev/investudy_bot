// Package bot — транспорт Telegram: запуск, проверка доступа, маршрутизация
// команд в обработчики.
package bot

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	tg "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"

	"investudy_bot/internal/access"
	"investudy_bot/internal/bot/handler"
	"investudy_bot/internal/config"
	"investudy_bot/internal/logger"
	"investudy_bot/internal/model"
	"investudy_bot/internal/report"
	"investudy_bot/internal/repository"
)

// Users — белый список доступа (реализуется internal/repository.Reader).
type Users interface {
	UserByTelegramID(ctx context.Context, telegramID int64) (model.User, error)
}

// commands перечисляет команды бота.
//
// Отдельной функцией, а не литералом внутри New: так список можно проверить
// тестом, тогда как New ходит в сеть за getMe и в тестах недоступен.
func commands(closed *handler.ClosedReports) []command {
	return []command{{
		name:        handler.Command,
		description: handler.CommandDescription,
		handle:      closed.Menu,
	}}
}

// command — команда бота: одна запись на маршрутизацию и на меню Telegram.
//
// Таблица общая намеренно. Список команд хранится на стороне Telegram, и если
// заполнять его отдельно от регистрации хендлеров, меню разойдётся с тем, что
// бот умеет, — молча и в ту сторону, где пользователь жмёт несуществующее.
type command struct {
	name        string
	description string
	handle      tg.HandlerFunc
}

type Bot struct {
	api      *tg.Bot
	commands []command
	users    Users
	// adminID пускается всегда, минуя таблицу: сразу после миграции она пуста,
	// и без такого обхода выдать доступ первому пользователю было бы некому.
	adminID int64

	inflight *inflight
	grace    time.Duration
}

func New(cfg config.TelegramConfig, reports *report.Service, users Users) (*Bot, error) {
	return newBot(cfg, reports, users)
}

// newBot — New с добавочными настройками библиотеки: тест подменяет ими
// адрес Telegram.
func newBot(cfg config.TelegramConfig, reports *report.Service, users Users, extra ...tg.Option) (*Bot, error) {
	b := &Bot{users: users, adminID: cfg.AdminID, inflight: newInflight(), grace: shutdownGrace}

	closed := handler.NewClosedReports(reports)
	b.commands = commands(closed)

	options := append([]tg.Option{
		// Горутину на команду заводит track, а не библиотека — см. inflight.
		tg.WithNotAsyncHandlers(),
		tg.WithMiddlewares(b.inflight.track, b.allowed),
		tg.WithDefaultHandler(b.unknown),
		// Ошибки самой библиотеки (сеть, разбор апдейта) иначе уходят
		// в stderr мимо slog и теряются в общем логе стенда.
		tg.WithErrorsHandler(func(err error) { logger.ERROR("telegram", "err", err) }),
	}, extra...)

	api, err := tg.New(cfg.Token, options...)
	if err != nil {
		return nil, fmt.Errorf("telegram: %w", err)
	}

	for _, c := range b.commands {
		api.RegisterHandler(tg.HandlerTypeMessageText, c.name, tg.MatchTypeExact, c.handle)
	}

	api.RegisterHandler(tg.HandlerTypeCallbackQueryData, handler.CallbackPrefix, tg.MatchTypePrefix, closed.Report)

	b.api = api

	return b, nil
}

// Run обслуживает апдейты до отмены контекста.
//
// В отличие от парсера и prunedb бот — демон: он не отрабатывает один прогон,
// а блокируется здесь, и штатная остановка по сигналу ошибкой не является.
// Возвращается, когда начатые команды ответили (или вышел срок): следом main
// закрывает пул, и раньше этого делать нельзя.
func (b *Bot) Run(ctx context.Context) error {
	b.publishCommands(ctx)

	logger.INF("bot started")
	b.api.Start(ctx)

	logger.INF("bot stopping", "grace", b.grace)
	b.inflight.wait(b.grace)
	logger.INF("bot stopped")

	return nil
}

// publishCommands переписывает меню команд в Telegram.
//
// Список живёт на стороне Telegram и переживает любую перевыкладку: команды,
// заведённые когда-то через BotFather, остаются в меню, даже если бот их давно
// не понимает, и вычистить их из кода иначе нельзя. SetMyCommands заменяет
// список целиком, поэтому лишние исчезают сами, а публикация при каждом старте
// делает меню производным от кода, а не отдельной настройкой, которую надо
// не забыть поправить.
//
// Публикуется в две области, и это не перестраховка. Telegram выбирает первый
// установленный список в порядке от узкого к широкому:
//
//	chat+язык → chat → all_private_chats+язык → all_private_chats →
//	default+язык → default
//
// Одна только default — последняя в очереди, и её перекрывает что угодно выше,
// в том числе список, заведённый под конкретный язык клиента, и в том числе
// пустой: меню тогда выглядит пустым, а публикация молча не действует.
// all_private_chats выигрывает у обеих default-записей и покрывает личные чаты,
// где ботом и пользуются; default остаётся для всего остального.
//
// Неудача бота не останавливает: меню — удобство, а не условие работы.
func (b *Bot) publishCommands(ctx context.Context) {
	menu := b.menu()

	scopes := map[string]models.BotCommandScope{
		"all_private_chats": &models.BotCommandScopeAllPrivateChats{},
		"default":           &models.BotCommandScopeDefault{},
	}

	for name, scope := range scopes {
		_, err := b.api.SetMyCommands(ctx, &tg.SetMyCommandsParams{
			Commands: menu,
			Scope:    scope,
		})
		if err != nil {
			logger.ERROR("publish commands", "scope", name, "err", err)

			continue
		}

		// Имена пишутся в лог, а не только их число: если меню в клиенте
		// выглядит не так, первый вопрос — что бот отправил, и ответ должен
		// быть в логе, а не добываться запросом к API.
		logger.INF("commands published", "scope", name, "commands", commandNames(menu))
	}
}

func commandNames(menu []models.BotCommand) string {
	names := make([]string, 0, len(menu))
	for _, m := range menu {
		names = append(names, m.Command)
	}

	return strings.Join(names, ", ")
}

// menu переводит таблицу команд в вид, который ждёт Telegram.
func (b *Bot) menu() []models.BotCommand {
	out := make([]models.BotCommand, 0, len(b.commands))
	for _, c := range b.commands {
		out = append(out, models.BotCommand{
			// Telegram отвергает имя с ведущей косой чертой, а RegisterHandler
			// без неё команду не поймает — отсюда и разные написания.
			Command:     strings.TrimPrefix(c.name, "/"),
			Description: c.description,
		})
	}

	return out
}

// allowed — проверка доступа перед любым обработчиком.
//
// Middleware, а не проверка внутри каждого хендлера: забыть её в новой команде
// проще простого, и цена забывчивости — финансовые данные постороннему.
// Обработчику достаётся политика автора: что из данных ему можно показать.
func (b *Bot) allowed(next tg.HandlerFunc) tg.HandlerFunc {
	return func(ctx context.Context, api *tg.Bot, update *models.Update) {
		user := sender(update)
		if user == 0 {
			return
		}

		if user == b.adminID {
			next(handler.WithPolicy(ctx, access.Full()), api, update)
			return
		}

		u, err := b.users.UserByTelegramID(ctx, user)
		if errors.Is(err, repository.ErrNotFound) {
			logger.WRN("access denied", "user", user)
			b.reply(ctx, update, "Нет доступа. Обратитесь к администратору.")

			return
		}
		if err != nil {
			// Ошибка базы — это не отказ в доступе, но и пустить нельзя:
			// сообщаем как о сбое, чтобы «нет доступа» не сбивало с толку.
			logger.ERROR("check access", "user", user, "err", err)
			b.reply(ctx, update, "Не удалось проверить доступ. Попробуйте позже.")

			return
		}

		// Роль не назначена (viewer из старой таблицы) — показывать нечего.
		policy, err := access.ForUser(u)
		if err != nil {
			logger.WRN("no policy", "user", user, "role", u.Role, "err", err)
			b.reply(ctx, update, "Роль не назначена — отчёт недоступен. Обратитесь к администратору.")

			return
		}

		next(handler.WithPolicy(ctx, policy), api, update)
	}
}

func (b *Bot) unknown(ctx context.Context, _ *tg.Bot, update *models.Update) {
	b.reply(ctx, update, "Не знаю такой команды. Доступен "+handler.Command)
}

// sender достаёт автора апдейта. Апдейты без пользователя (правки каналов,
// служебные) до обработчиков не доходят вовсе.
func sender(update *models.Update) int64 {
	switch {
	case update.Message != nil:
		return update.Message.From.ID
	case update.CallbackQuery != nil:
		return update.CallbackQuery.From.ID
	}

	return 0
}

func chat(update *models.Update) int64 {
	switch {
	case update.Message != nil:
		return update.Message.Chat.ID
	case update.CallbackQuery != nil && update.CallbackQuery.Message.Message != nil:
		return update.CallbackQuery.Message.Message.Chat.ID
	}

	return 0
}

func (b *Bot) reply(ctx context.Context, update *models.Update, text string) {
	id := chat(update)
	if id == 0 {
		return
	}

	_, err := b.api.SendMessage(ctx, &tg.SendMessageParams{
		ChatID: id,
		Text:   text,
		// Заодно снимает reply-клавиатуру, оставшуюся от предыдущей версии
		// бота: своей он не заводит, а чужая живёт на клиенте до явного снятия.
		ReplyMarkup: &models.ReplyKeyboardRemove{RemoveKeyboard: true},
	})
	if err != nil {
		logger.ERROR("send message", "chat", id, "err", err)
	}
}
