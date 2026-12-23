// Package settings — правка настроек из админки (таблица settings).
//
// Читают настройки те, кому они нужны (auth, report), и каждый сам подставляет
// значения по умолчанию. Здесь — то, что видит и меняет администратор: действующие
// значения, проверка новых и запись. Границ в базе нет, их держит Validate.
package settings

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"investudy_bot/internal/auth"
	"investudy_bot/internal/lib/period"
	"investudy_bot/internal/model"
	"investudy_bot/internal/pnl"
	"investudy_bot/internal/repository"
)

// ValidationError — правка отвергнута; Problems — по пункту на нарушение.
type ValidationError struct {
	Problems []string
}

func (e ValidationError) Error() string {
	return "неверные настройки: " + strings.Join(e.Problems, "; ")
}

// Store — настройки входа и запись (реализует repository.Users).
type Store interface {
	AuthSettings(ctx context.Context) (model.AuthSettings, error)
	SaveSettings(ctx context.Context, values map[string]any) error
}

// Reader — сводка бота и справочник статей (реализует repository.Reader).
type Reader interface {
	ClosedReportsSettings(ctx context.Context) (model.ClosedReportsSettings, error)
	Items(ctx context.Context) ([]pnl.Ref, error)
}

// Reports — действующие настройки отчётов (реализует report.Service).
type Reports interface {
	PnlLimits(ctx context.Context) (period.Limits, error)
	ClosingDays(ctx context.Context) (int, error)
}

type Service struct {
	store   Store
	reader  Reader
	reports Reports
}

func New(store Store, reader Reader, reports Reports) *Service {
	return &Service{store: store, reader: reader, reports: reports}
}

// Item — статья в списке исключений сводки бота.
type Item struct {
	Name     string
	Excluded bool
}

// Settings — действующие значения: те, по которым сервис работает сейчас, включая
// подставленные вместо пустых.
type Settings struct {
	ClosingDays int
	Pnl         model.PnlSettings
	Auth        model.AuthSettings
	// Items — весь справочник и исключения, которых в нём (ещё) нет.
	Items []Item
}

// Patch — новые значения; nil — раздел не меняется.
type Patch struct {
	ClosingDays   *int
	Pnl           *model.PnlSettings
	Auth          *model.AuthSettings
	ExcludedItems *[]string
}

func (s *Service) Get(ctx context.Context) (Settings, error) {
	days, err := s.reports.ClosingDays(ctx)
	if err != nil {
		return Settings{}, err
	}

	lim, err := s.reports.PnlLimits(ctx)
	if err != nil {
		return Settings{}, err
	}

	policy, err := auth.LoadPolicy(ctx, s.store)
	if err != nil {
		return Settings{}, err
	}

	items, err := s.items(ctx)
	if err != nil {
		return Settings{}, err
	}

	return Settings{
		ClosingDays: days,
		Pnl:         model.PnlSettings{DefaultMonths: lim.DefaultMonths, MaxColumns: lim.MaxColumns},
		Auth: model.AuthSettings{
			SessionTTLDays:     int(policy.SessionTTL / (24 * time.Hour)),
			LoginMaxFailures:   policy.MaxFailures,
			LoginWindowMinutes: int(policy.FailureWindow / time.Minute),
			MinPasswordLength:  policy.MinPasswordLen,
		},
		Items: items,
	}, nil
}

// Update записывает присланные разделы одной транзакцией и отдаёт всё, что действует
// после неё. Одно нарушение отменяет правку целиком.
func (s *Service) Update(ctx context.Context, p Patch) (Settings, error) {
	problems := Validate(p)
	values := make(map[string]any)

	if p.ClosingDays != nil {
		values[repository.PeriodsKey] = model.PeriodSettings{ClosingDays: p.ClosingDays}
	}
	if p.Pnl != nil {
		values[repository.PnlKey] = *p.Pnl
	}
	if p.Auth != nil {
		values[repository.AuthKey] = *p.Auth
	}
	if p.ExcludedItems != nil {
		known, err := s.items(ctx)
		if err != nil {
			return Settings{}, err
		}

		excluded := normalize(*p.ExcludedItems)
		problems = append(problems, unknown(excluded, known)...)
		values[repository.ClosedReportsKey] = model.ClosedReportsSettings{ExcludedItems: excluded}
	}

	if len(values) == 0 {
		problems = append(problems, "Нечего сохранять: не прислано ни одной настройки")
	}
	if len(problems) > 0 {
		return Settings{}, ValidationError{Problems: problems}
	}

	if err := s.store.SaveSettings(ctx, values); err != nil {
		return Settings{}, err
	}

	return s.Get(ctx)
}

// Validate проверяет значения, для которых не нужна база. Верхние границы — защита от
// опечатки: лишний ноль в сроке закрытия оставил бы дашборд в прошлом году.
//
// Названия — как подписи полей на странице: сообщение стоит под ними.
func Validate(p Patch) []string {
	var problems []string

	check := func(name string, value, from, to int) {
		if value < from || value > to {
			problems = append(problems, fmt.Sprintf("%s: допустимо от %d до %d", name, from, to))
		}
	}

	if p.ClosingDays != nil {
		check("Срок закрытия, дней", *p.ClosingDays, 0, 90)
	}

	if p.Pnl != nil {
		check("Колонок не больше", p.Pnl.MaxColumns, 1, 24)
		check("Месяцев по умолчанию", p.Pnl.DefaultMonths, 1, 24)

		if p.Pnl.DefaultMonths > p.Pnl.MaxColumns {
			problems = append(problems, "Месяцев по умолчанию не может быть больше, чем колонок")
		}
	}

	if p.Auth != nil {
		check("Срок сессии, дней", p.Auth.SessionTTLDays, 1, 365)
		// Меньше трёх — человек запрёт себя одной опечаткой.
		check("Неудачных попыток подряд", p.Auth.LoginMaxFailures, 3, 20)
		check("Запрет на вход, минут", p.Auth.LoginWindowMinutes, 1, 24*60)
		check("Длина пароля, символов", p.Auth.MinPasswordLength, 8, 64)
	}

	return problems
}

// items — справочник статей с отметками. Исключение, которого в справочнике нет,
// остаётся в списке: статья попадает туда только с первой проводкой.
func (s *Service) items(ctx context.Context) ([]Item, error) {
	cfg, err := s.reader.ClosedReportsSettings(ctx)
	// Без строки бот отказывается считать сводку; страница нужна, чтобы её завести.
	if err != nil && !errors.Is(err, repository.ErrSettingNotFound) {
		return nil, err
	}

	refs, err := s.reader.Items(ctx)
	if err != nil {
		return nil, err
	}

	excluded := normalize(cfg.ExcludedItems)
	seen := make(map[string]bool, len(refs))
	out := make([]Item, 0, len(refs))

	for _, ref := range refs {
		key := itemKey(ref.Name)
		if key == "" || seen[key] {
			continue
		}

		seen[key] = true
		out = append(out, Item{Name: ref.Name, Excluded: slices.Contains(excluded, key)})
	}

	for _, name := range excluded {
		if !seen[name] {
			out = append(out, Item{Name: name, Excluded: true})
		}
	}

	slices.SortFunc(out, func(a, b Item) int { return strings.Compare(itemKey(a.Name), itemKey(b.Name)) })

	return out, nil
}

// unknown — статьи, которых нет в списке. Опечатка в имени ничего не исключила бы, и
// сводка молча задвоилась бы.
func unknown(names []string, known []Item) []string {
	var problems []string

	for _, name := range names {
		if !slices.ContainsFunc(known, func(it Item) bool { return itemKey(it.Name) == name }) {
			problems = append(problems, fmt.Sprintf("Статьи «%s» нет в справочнике", name))
		}
	}

	return problems
}

// itemKey — имя статьи для сравнения: так же его сравнивает отчёт бота.
func itemKey(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

func normalize(names []string) []string {
	out := make([]string, 0, len(names))

	for _, name := range names {
		if key := itemKey(name); key != "" && !slices.Contains(out, key) {
			out = append(out, key)
		}
	}

	return out
}
