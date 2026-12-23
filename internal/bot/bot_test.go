package bot

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	tg "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"

	"investudy_bot/internal/access"
	"investudy_bot/internal/bot/handler"
	"investudy_bot/internal/lib/period"
	"investudy_bot/internal/model"
	"investudy_bot/internal/repository"
)

// Таблица команд кормит и маршрутизацию, и меню Telegram, но написание имени
// в них разное: RegisterHandler ждёт «/name», SetMyCommands — «name».
// Ошибка тихая — Telegram отвергнет весь список, и меню останется старым.
func TestCommandsAreWellFormed(t *testing.T) {
	b := &Bot{commands: commands(handler.NewClosedReports(nil))}

	if len(b.commands) == 0 {
		t.Fatal("список команд пуст: меню окажется пустым, а команды — незарегистрированными")
	}

	for _, c := range b.commands {
		if !strings.HasPrefix(c.name, "/") {
			t.Errorf("%q: RegisterHandler не поймает команду без ведущей косой черты", c.name)
		}
		if c.description == "" {
			t.Errorf("%q: Telegram отвергает команду с пустым описанием", c.name)
		}
		if c.handle == nil {
			t.Errorf("%q: команда попадёт в меню, но не сработает", c.name)
		}
	}

	for _, m := range b.menu() {
		if strings.HasPrefix(m.Command, "/") {
			t.Errorf("%q: Telegram отвергает имя с косой чертой", m.Command)
		}
		if n := len(m.Command); n < 1 || n > 32 {
			t.Errorf("%q: длина имени %d вне допустимых 1..32", m.Command, n)
		}
		if strings.ContainsAny(m.Command, " /") {
			t.Errorf("%q: имя не должно содержать пробел или косую черту", m.Command)
		}
		if n := len([]rune(m.Description)); n < 1 || n > 256 {
			t.Errorf("%q: длина описания %d вне допустимых 1..256", m.Command, n)
		}
	}
}

// Меню обязано покрывать ровно то, что бот понимает: лишняя строка — кнопка,
// на которую бот ответит «не знаю такой команды».
func TestMenuMatchesCommands(t *testing.T) {
	b := &Bot{commands: commands(handler.NewClosedReports(nil))}

	menu := b.menu()
	if len(menu) != len(b.commands) {
		t.Fatalf("в меню %d команд, зарегистрировано %d", len(menu), len(b.commands))
	}

	for i, c := range b.commands {
		if want := strings.TrimPrefix(c.name, "/"); menu[i].Command != want {
			t.Errorf("меню[%d] = %q, want %q", i, menu[i].Command, want)
		}
	}
}

// Проверяет то, что нельзя увидеть по типам: как запрос выглядит на проводе
// и в какие области уходит.
//
// Telegram отвергает имя с ведущей косой чертой и требует у области поле type,
// которое появляется только через MarshalCustom. Область важна не меньше:
// он берёт первый установленный список в порядке chat → all_private_chats →
// default, поэтому публикация в одну только default перекрывается чем угодно
// выше, включая пустой список. Обе ошибки обнаружились бы иначе лишь тем, что
// меню в клиенте молча осталось прежним, без ошибки в логе.
func TestPublishCommandsRequest(t *testing.T) {
	var (
		mu    sync.Mutex
		sent  []string
		types []string
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/setMyCommands") {
			t.Errorf("неожиданный метод API: %s", r.URL.Path)
		}

		body, _ := io.ReadAll(r.Body)

		mu.Lock()
		sent = append(sent, string(body))
		for _, scope := range []string{"all_private_chats", "default"} {
			if strings.Contains(string(body), `"type":"`+scope+`"`) {
				types = append(types, scope)
			}
		}
		mu.Unlock()

		_, _ = w.Write([]byte(`{"ok":true,"result":true}`))
	}))
	defer srv.Close()

	api, err := tg.New("test-token", tg.WithServerURL(srv.URL), tg.WithSkipGetMe())
	if err != nil {
		t.Fatalf("new: %v", err)
	}

	b := &Bot{api: api, commands: commands(handler.NewClosedReports(nil))}
	b.publishCommands(context.Background())

	if len(sent) != 2 {
		t.Fatalf("отправлено %d запросов, want 2 (по области на каждый)", len(sent))
	}

	sort.Strings(types)
	if want := []string{"all_private_chats", "default"}; !slices.Equal(types, want) {
		t.Errorf("области = %v, want %v", types, want)
	}

	for _, body := range sent {
		if !strings.Contains(body, `"command":"closed_reports"`) {
			t.Errorf("в запросе нет команды:\n%s", body)
		}
		if strings.Contains(body, `"command":"/`) {
			t.Errorf("имя ушло с ведущей косой чертой — Telegram отвергнет список:\n%s", body)
		}
	}
}

type fakeUsers map[int64]model.User

func (f fakeUsers) UserByTelegramID(_ context.Context, id int64) (model.User, error) {
	u, ok := f[id]
	if !ok {
		return model.User{}, repository.ErrNotFound
	}

	return u, nil
}

type fakeReports struct{ got []access.Policy }

func (f *fakeReports) Closed(_ context.Context, p access.Policy, _ period.Kind, _ time.Time) (model.ClosedReport, error) {
	f.got = append(f.got, p)
	return model.ClosedReport{Limited: !p.AllData}, nil
}

// Нажатие кнопки от middleware до отчёта: каждому — политика его роли,
// постороннему и человеку без роли — отказ без расчёта.
func TestReportGetsPolicyOfSender(t *testing.T) {
	var sent []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/sendMessage") {
			_ = r.ParseMultipartForm(1 << 20)
			sent = append(sent, r.FormValue("text"))
			_, _ = w.Write([]byte(`{"ok":true,"result":{}}`))

			return
		}
		_, _ = w.Write([]byte(`{"ok":true,"result":true}`))
	}))
	defer srv.Close()

	api, err := tg.New("test-token", tg.WithServerURL(srv.URL), tg.WithSkipGetMe())
	if err != nil {
		t.Fatal(err)
	}

	reports := &fakeReports{}
	b := &Bot{api: api, adminID: 1, users: fakeUsers{
		2: {Role: "division_head", Divisions: []model.Ref{{ID: 7}, {ID: 9}}},
		3: {Role: "cfo"},
		4: {Role: "viewer"},
	}}
	handle := b.allowed(handler.NewClosedReports(reports).Report)

	press := func(user int64) string {
		sent = nil
		handle(context.Background(), api, &models.Update{CallbackQuery: &models.CallbackQuery{
			From: models.User{ID: user}, Data: handler.CallbackPrefix + string(period.PreviousMonth),
			Message: models.MaybeInaccessibleMessage{Message: &models.Message{Chat: models.Chat{ID: user}}},
		}})

		return strings.Join(sent, "\n")
	}

	const limited = "доступные вашей роли"

	if text := press(1); strings.Contains(text, limited) || len(reports.got) != 1 || !reports.got[0].AllData {
		t.Errorf("TELEGRAM_ADMIN_ID: %+v %q", reports.got, text)
	}
	if text := press(2); !strings.Contains(text, limited) || len(reports.got) != 2 ||
		!reflect.DeepEqual(reports.got[1], access.Policy{LastLine: "1", Divisions: model.Divisions{IDs: []int32{7, 9}}}) {
		t.Errorf("руководитель: %+v %q", reports.got, text)
	}
	if text := press(3); strings.Contains(text, limited) || len(reports.got) != 3 || !reports.got[2].AllData {
		t.Errorf("финдир: %+v %q", reports.got, text)
	}
	if text := press(4); !strings.Contains(text, "Роль не назначена") || len(reports.got) != 3 {
		t.Errorf("без роли: %+v %q", reports.got, text)
	}
	if text := press(5); !strings.Contains(text, "Нет доступа") || len(reports.got) != 3 {
		t.Errorf("посторонний: %+v %q", reports.got, text)
	}

	// Мимо middleware — отказ, а не полный отчёт.
	handle = handler.NewClosedReports(reports).Report
	if text := press(1); !strings.Contains(text, "Не удалось") || len(reports.got) != 3 {
		t.Errorf("без политики: %+v %q", reports.got, text)
	}
}
