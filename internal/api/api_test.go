package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/guregu/null/v6"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/xuri/excelize/v2"
	"go.yaml.in/yaml/v3"

	apispec "investudy_bot/api"
	"investudy_bot/internal/access"
	"investudy_bot/internal/api"
	"investudy_bot/internal/api/handler"
	"investudy_bot/internal/api/oas"
	"investudy_bot/internal/auth"
	"investudy_bot/internal/lib/period"
	"investudy_bot/internal/model"
	"investudy_bot/internal/pnl"
	"investudy_bot/internal/report"
	"investudy_bot/internal/repository"
	"investudy_bot/internal/settings"
	"investudy_bot/internal/structure"
	"investudy_bot/internal/users"
)

// Тест требует пустой БД с накатанными миграциями, как и тесты репозитория:
//
//	make test-integration TEST_DATABASE_URL=postgres://...
//
// Без переменной пропускается.

const password = "long enough password"

type env struct {
	t     *testing.T
	app   *fiber.App
	pool  *pgxpool.Pool
	users *users.Service
	sales int64
}

func setup(t *testing.T) *env {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := context.Background()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)

	if _, err = pool.Exec(ctx, `TRUNCATE snapshots, divisions, items, sub_items, fin_types, vids, users CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	publish(t, pool)

	store := repository.NewUsers(pool)

	authSvc, err := auth.New(store)
	if err != nil {
		t.Fatal(err)
	}

	usersSvc := users.New(store)
	tokens := auth.NewTokens(store)
	reader := repository.NewReader(pool)
	reports := report.New(reader)
	h := handler.New(authSvc, tokens, usersSvc, reports, settings.New(store, reader, reports),
		structure.New(reader, store, reports), store, false)

	app, err := api.New(h, authSvc, tokens, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}

	e := &env{t: t, app: app, pool: pool, users: usersSvc}

	if err = pool.QueryRow(ctx, `SELECT id FROM divisions WHERE name = 'отдел продаж'`).Scan(&e.sales); err != nil {
		t.Fatalf("division: %v", err)
	}

	return e
}

func row(period string, sum float64, division, item, subItem string) model.Row {
	d, _ := time.Parse("02.01.2006", period)

	return model.Row{
		Date: null.TimeFrom(d), Period: null.TimeFrom(d), SumDash: null.FloatFrom(sum),
		Division: division, Item: item, SubItem: subItem,
	}
}

func publish(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()

	ctx := context.Background()

	tx, err := repository.NewStore(pool).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	id, err := tx.BeginSnapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}

	n, err := tx.InsertRows(ctx, id, []model.Row{
		row("01.03.2026", 1000, "отдел продаж", "доходы", "курсы"),
		row("01.03.2026", 700, "ВИ", "доходы", "курсы"),
		row("01.03.2026", -300, "отдел продаж", "произв. расходы", "аренда"),
		row("01.03.2026", -200, "ВИ", "произв. расходы", "аренда"),
		row("01.03.2026", -50, "руководство", "админ. расходы", "аренда"),
		row("01.03.2026", 20, "руководство", "прочие доходы", "проценты"),
		row("01.03.2026", -100, "руководство", "дивиденды", "учредитель"),
		row("01.03.2026", 5, "отдел продаж", "новая статья", ""),
		row("01.03.2026", 400, "руководство", "перевод", ""),
	})
	if err != nil {
		t.Fatal(err)
	}

	if err = tx.FinishSnapshot(ctx, id, n); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}

// user заводит пользователя с логином и паролем.
func (e *env) user(login string, role access.Role, division int64, admin bool) model.User {
	e.t.Helper()

	in := model.UserInput{Login: null.StringFrom(login), Role: string(role), IsAdmin: admin}
	if division != 0 {
		in.DivisionIDs = []int32{int32(division)}
	}

	u, err := e.users.Create(context.Background(), in, password)
	if err != nil {
		e.t.Fatalf("create %s: %v", login, err)
	}

	return u
}

// do выполняет запрос; cookie — значение cookie сессии или "".
func (e *env) do(method, path, cookie string, body any) *http.Response {
	e.t.Helper()

	return e.send(method, path, body, func(req *http.Request) {
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: handler.CookieName, Value: cookie})
		}
	})
}

// bearer выполняет запрос с заголовком Authorization.
func (e *env) bearer(method, path, authorization string) *http.Response {
	e.t.Helper()

	return e.send(method, path, nil, func(req *http.Request) {
		req.Header.Set("Authorization", authorization)
	})
}

func (e *env) send(method, path string, body any, prepare func(*http.Request)) *http.Response {
	e.t.Helper()

	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}

	req := httptest.NewRequest(method, path, r)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	prepare(req)

	resp, err := e.app.Test(req, fiber.TestConfig{Timeout: 10 * time.Second})
	if err != nil {
		e.t.Fatalf("%s %s: %v", method, path, err)
	}

	return resp
}

func (e *env) login(login string) string {
	e.t.Helper()

	cookie, _ := e.loginAs(login)

	return cookie
}

// loginAs входит и возвращает cookie сессии вместе с телом ответа.
func (e *env) loginAs(login string) (string, oas.Me) {
	e.t.Helper()

	resp := e.do(http.MethodPost, "/api/auth/login", "", oas.LoginRequest{Login: login, Password: password})
	if resp.StatusCode != http.StatusOK {
		e.t.Fatalf("login %s: %d %s", login, resp.StatusCode, read(resp))
	}

	me := decode[oas.Me](e.t, resp)

	for _, c := range resp.Cookies() {
		if c.Name == handler.CookieName {
			if !c.HttpOnly || c.SameSite != http.SameSiteLaxMode {
				e.t.Errorf("cookie без HttpOnly/SameSite=Lax: %+v", c)
			}

			return c.Value, me
		}
	}

	e.t.Fatalf("login %s: cookie не выдана", login)

	return "", me
}

func read(resp *http.Response) string {
	b, _ := io.ReadAll(resp.Body)
	return string(b)
}

func decode[T any](t *testing.T, resp *http.Response) T {
	t.Helper()

	var v T
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
		t.Fatalf("decode: %v", err)
	}

	return v
}

func (e *env) pnl(cookie string) oas.PnlReport {
	e.t.Helper()

	resp := e.do(http.MethodGet, "/api/pnl?cols=2026-03", cookie, nil)
	if resp.StatusCode != http.StatusOK {
		e.t.Fatalf("pnl: %d %s", resp.StatusCode, read(resp))
	}

	return decode[oas.PnlReport](e.t, resp)
}

func codes(r oas.PnlReport) string {
	out := make([]string, len(r.Lines))
	for i, l := range r.Lines {
		out[i] = l.Code
	}

	return strings.Join(out, ",")
}

// Граница роли: ни одной строки ниже, руководителю — только своё
// подразделение даже в раскрытии; неразмеченные — администратору и финдиру.
func TestPnlPolicyPerRole(t *testing.T) {
	e := setup(t)

	e.user("cfo", access.CFO, 0, false)
	e.user("coo", access.COO, 0, false)
	e.user("cco", access.CCO, 0, false)
	e.user("head", access.DivisionHead, e.sales, false)

	cases := []struct {
		login, codes, last string
		unmapped           bool
	}{
		{"cfo", "1.1,1.2,1.3,1,2,3,4,5.1,5.2,5.3,6,7.1,7.2,7.3,7.4,7.5,8", "1070.00", true},
		{"coo", "1.1,1.2,1.3,1,2,3,4", "1150.00", false},
		{"cco", "1.1,1.2,1.3,1,2,3,4,5.1,5.2,5.3,6", "1170.00", false},
		// Руководитель: только отдел продаж — 1000 - 300.
		{"head", "1.1,1.2,1.3,1", "700.00", false},
	}

	for _, c := range cases {
		r := e.pnl(e.login(c.login))

		if got := codes(r); got != c.codes {
			t.Errorf("%s: строки %s, ждали %s", c.login, got, c.codes)
		}
		if got := r.Lines[len(r.Lines)-1].Values[0]; got != c.last {
			t.Errorf("%s: последняя строка %s, ждали %s", c.login, got, c.last)
		}
		if !r.Incomplete {
			t.Errorf("%s: неразмеченная статья не подняла флаг неполноты", c.login)
		}
		if (r.Unmapped != nil) != c.unmapped {
			t.Errorf("%s: неразмеченные видны=%v, ждали %v", c.login, r.Unmapped != nil, c.unmapped)
		}
	}

	head := e.pnl(e.login("head"))
	for _, l := range head.Lines {
		if l.Children == nil {
			continue
		}

		for _, n := range *l.Children {
			if n.Dim == oas.PnlDimDivision && (n.Id == nil || int64(*n.Id) != e.sales) {
				t.Errorf("руководитель видит чужое подразделение %q в %s", n.Name, l.Code)
			}
		}
	}
}

// Срок сессии берётся из settings: меняем настройку — меняется и Max-Age
// cookie, и expires_at в базе, без перезапуска.
func TestSessionTTLFromSettings(t *testing.T) {
	e := setup(t)
	e.user("cfo", access.CFO, 0, true)

	ctx := context.Background()

	e.setSetting("auth", `{"session_ttl_days": 30, "login_max_failures": 5, "login_window_minutes": 15, "min_password_length": 10}`)

	resp := e.do(http.MethodPost, "/api/auth/login", "", oas.LoginRequest{Login: "cfo", Password: password})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login: %d %s", resp.StatusCode, read(resp))
	}

	var maxAge int
	for _, c := range resp.Cookies() {
		if c.Name == handler.CookieName {
			maxAge = c.MaxAge
		}
	}
	if want := 30 * 24 * 3600; maxAge != want {
		t.Errorf("Max-Age = %d, ждали %d (30 дней)", maxAge, want)
	}

	var days float64
	err := e.pool.QueryRow(ctx, `SELECT extract(epoch FROM (expires_at - created_at)) / 86400 FROM sessions`).Scan(&days)
	if err != nil || days < 29.99 || days > 30.01 {
		t.Errorf("expires_at - created_at = %.2f дней, err=%v, ждали 30", days, err)
	}

	// Нуль в настройке — срок по умолчанию в 1 день, вход не ломается.
	e.setSetting("auth", `{"session_ttl_days": 0}`)
	resp = e.do(http.MethodPost, "/api/auth/login", "", oas.LoginRequest{Login: "cfo", Password: password})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("session_ttl_days=0: %d, ждали 200", resp.StatusCode)
	}
	for _, c := range resp.Cookies() {
		if c.Name == handler.CookieName && c.MaxAge != 24*3600 {
			t.Errorf("Max-Age = %d, ждали сутки", c.MaxAge)
		}
	}
}

// setSetting меняет настройку в общей базе и возвращает прежнее значение при
// выходе из теста: следующие тесты ждут сид миграции.
func (e *env) setSetting(key, value string) {
	e.t.Helper()

	ctx := context.Background()

	var old, description string
	err := e.pool.QueryRow(ctx, `SELECT value::text, coalesce(description, '') FROM settings WHERE key = $1`, key).
		Scan(&old, &description)
	if err != nil {
		e.t.Fatalf("read setting %s: %v", key, err)
	}

	// Upsert, а не UPDATE: тест может удалить строку вовсе (проверка «нет
	// настройки»), и восстановить её надо целиком, с описанием.
	e.t.Cleanup(func() {
		_, _ = e.pool.Exec(ctx, `
			INSERT INTO settings (key, value, description) VALUES ($1, $2, nullif($3, ''))
			ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, description = EXCLUDED.description`,
			key, old, description)
	})

	if _, err := e.pool.Exec(ctx, `UPDATE settings SET value = $2 WHERE key = $1`, key, value); err != nil {
		e.t.Fatalf("set setting %s: %v", key, err)
	}
}

// Потолок колонок и месяцы по умолчанию — из settings (ключ pnl), и потолок
// доезжает до фронта в ответе.
func TestPnlLimitsFromSettings(t *testing.T) {
	e := setup(t)
	e.user("cfo", access.CFO, 0, true)
	cookie := e.login("cfo")

	report := func(query string) (int, oas.PnlReport) {
		resp := e.do(http.MethodGet, "/api/pnl"+query, cookie, nil)
		if resp.StatusCode != http.StatusOK {
			return resp.StatusCode, oas.PnlReport{}
		}

		return resp.StatusCode, decode[oas.PnlReport](t, resp)
	}

	// Сид миграции: 12 колонок, 6 месяцев по умолчанию.
	if code, r := report(""); code != http.StatusOK || r.MaxColumns != 12 || len(r.Columns) != 6 {
		t.Fatalf("по умолчанию: %d, max_columns=%d, колонок %d", code, r.MaxColumns, len(r.Columns))
	}

	// Срок закрытия — 20 дней (сид миграции), при 0 период закрыт сразу.
	now := time.Now()
	last := now.AddDate(0, 0, -now.Day()) // последний день прошлого месяца
	closed := func() []bool {
		_, r := report("?cols=2020-01," + last.Format("2006-01") + "," + now.Format("2006-01"))
		out := make([]bool, len(r.Columns))
		for i, c := range r.Columns {
			out[i] = c.Closed
		}

		return out
	}
	if got, want := closed(), []bool{true, now.Day() > 20, false}; !slices.Equal(got, want) {
		t.Errorf("закрыты %v, ждали %v", got, want)
	}
	e.setSetting("periods", `{"closing_days": 0}`)
	if got := closed(); !slices.Equal(got, []bool{true, true, false}) {
		t.Errorf("срок 0: закрыты %v", got)
	}

	e.setSetting("pnl", `{"default_months": 3, "max_columns": 2}`)

	if code, r := report(""); code != http.StatusOK || r.MaxColumns != 2 || len(r.Columns) != 2 {
		t.Errorf("месяцев 3 при потолке 2 должно быть 2 колонки: %d, max_columns=%d, колонок %d", code, r.MaxColumns, len(r.Columns))
	}
	if code, _ := report("?cols=2026-01,2026-02"); code != http.StatusOK {
		t.Errorf("две колонки при потолке 2: %d", code)
	}
	if code, _ := report("?cols=2026-01,2026-02,2026-03"); code != http.StatusBadRequest {
		t.Errorf("три колонки при потолке 2: %d, ждали 400", code)
	}

	// Потолок можно поднять выше прежних 12.
	e.setSetting("pnl", `{"default_months": 6, "max_columns": 20}`)

	if code, r := report("?cols=2025-01,2025-02,2025-03,2025-04,2025-05,2025-06,2025-07,2025-08,2025-09,2025-10,2025-11,2025-12,2026-01"); code != http.StatusOK || r.MaxColumns != 20 {
		t.Errorf("13 колонок при потолке 20: %d, max_columns=%d", code, r.MaxColumns)
	}

	// Строки нет вовсе — значения из кода, отчёт не падает. setSetting выше
	// уже запомнил исходную строку и вернёт её целиком.
	if _, err := e.pool.Exec(context.Background(), `DELETE FROM settings WHERE key = 'pnl'`); err != nil {
		t.Fatal(err)
	}
	if code, r := report(""); code != http.StatusOK || r.MaxColumns != 12 || len(r.Columns) != 6 {
		t.Errorf("без настройки: %d, max_columns=%d, колонок %d, ждали 12 и 6", code, r.MaxColumns, len(r.Columns))
	}
}

// Минимальная длина пароля — из settings (ключ auth): и при заведении, и при
// смене пароля.
func TestMinPasswordLengthFromSettings(t *testing.T) {
	e := setup(t)
	admin := e.user("cfo", access.CFO, 0, true)
	cookie := e.login("cfo")

	login, pw := "newbie", "fifteen chars!!!"
	create := func() int {
		return e.do(http.MethodPost, "/api/admin/users", cookie,
			oas.UserCreate{Login: &login, Password: &pw, Role: oas.Coo}).StatusCode
	}

	e.setSetting("auth", `{"session_ttl_days": 90, "login_max_failures": 5, "login_window_minutes": 15, "min_password_length": 20}`)

	if code := create(); code != http.StatusBadRequest {
		t.Errorf("пароль из 15 знаков при минимуме 20: %d, ждали 400", code)
	}
	if code := e.do(http.MethodPut, "/api/admin/users/"+itoa(admin.ID)+"/password", cookie,
		oas.PasswordSet{Password: pw}).StatusCode; code != http.StatusBadRequest {
		t.Errorf("смена на короткий пароль: %d, ждали 400", code)
	}

	e.setSetting("auth", `{"session_ttl_days": 90, "login_max_failures": 5, "login_window_minutes": 15, "min_password_length": 8}`)

	if code := create(); code != http.StatusCreated {
		t.Errorf("пароль из 15 знаков при минимуме 8: %d, ждали 201", code)
	}
}

// Ответ входа несёт пользователя: id, роль, имя, подразделение руководителя —
// фронту не нужен второй запрос. Тело то же, что у /api/me.
func TestLoginResponse(t *testing.T) {
	e := setup(t)

	if _, err := e.users.Create(context.Background(), model.UserInput{
		Login: null.StringFrom("head"), Username: null.StringFrom("Иван Петров"),
		Role: string(access.DivisionHead), DivisionIDs: []int32{int32(e.sales)},
	}, password); err != nil {
		t.Fatal(err)
	}
	e.user("cfo", access.CFO, 0, true)

	cookie, me := e.loginAs("head")

	if me.Id == 0 || me.Role != oas.DivisionHead || me.Username == nil || *me.Username != "Иван Петров" {
		t.Errorf("вход руководителя: %+v", me)
	}
	if me.Divisions == nil || len(*me.Divisions) != 1 || (*me.Divisions)[0] != (oas.Ref{Id: int32(e.sales), Name: "отдел продаж"}) {
		t.Errorf("подразделение в ответе входа: %+v", me.Divisions)
	}
	if me.IsAdmin || !me.HasReport || me.SeesUnmapped || me.LastLine == nil || *me.LastLine != "1" {
		t.Errorf("права в ответе входа: %+v", me)
	}

	// Тот же ответ, что отдаёт /api/me, — а подразделения нет, если не задано.
	if again := decode[oas.Me](t, e.do(http.MethodGet, "/api/me", cookie, nil)); again.Id != me.Id || again.Role != me.Role {
		t.Errorf("/api/me расходится с ответом входа: %+v и %+v", again, me)
	}

	_, cfo := e.loginAs("cfo")
	if cfo.Divisions != nil || !cfo.IsAdmin || cfo.LastLine != nil {
		t.Errorf("вход финдира: %+v", cfo)
	}
}

func TestAuthRequired(t *testing.T) {
	e := setup(t)
	e.user("cfo", access.CFO, 0, true)

	for _, path := range []string{"/api/me", "/api/pnl", "/api/snapshots", "/api/admin/users"} {
		if resp := e.do(http.MethodGet, path, "", nil); resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s без сессии: %d", path, resp.StatusCode)
		}
		if resp := e.do(http.MethodGet, path, "forged-token", nil); resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s с поддельной cookie: %d", path, resp.StatusCode)
		}
	}

	// Документация открыта без сессии: иначе её не из чего открыть до входа.
	for _, path := range []string{"/api/docs", "/api/openapi.yaml", "/api/docs/external", "/api/external.yaml", "/healthz"} {
		if resp := e.do(http.MethodGet, path, "", nil); resp.StatusCode != http.StatusOK {
			t.Errorf("%s без сессии: %d, ждали 200", path, resp.StatusCode)
		}
	}

	resp := e.do(http.MethodPost, "/api/auth/login", "", oas.LoginRequest{Login: "cfo", Password: "wrong"})
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("неверный пароль: %d", resp.StatusCode)
	}

	cookie := e.login("cfo")

	me := decode[oas.Me](t, e.do(http.MethodGet, "/api/me", cookie, nil))
	if me.Role != oas.Cfo || !me.IsAdmin || !me.HasReport || !me.SeesUnmapped || me.LastLine != nil {
		t.Errorf("me: %+v", me)
	}

	if resp = e.do(http.MethodPost, "/api/auth/logout", cookie, nil); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("logout: %d", resp.StatusCode)
	}
	if resp = e.do(http.MethodGet, "/api/me", cookie, nil); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("сессия жива после выхода: %d", resp.StatusCode)
	}
}

// Админские ручки закрыты для не-администратора — в том числе путём
// в другом регистре, который иначе прошёл бы мимо проверки префикса.
func TestAdminOnly(t *testing.T) {
	e := setup(t)
	e.user("cfo", access.CFO, 0, true)
	e.user("coo", access.COO, 0, false)

	coo := e.login("coo")

	for _, path := range []string{"/api/admin/users", "/api/admin/divisions"} {
		if resp := e.do(http.MethodGet, path, coo, nil); resp.StatusCode != http.StatusForbidden {
			t.Errorf("%s не-администратору: %d", path, resp.StatusCode)
		}
	}

	for _, path := range []string{"/API/admin/users", "/api/Admin/users", "/api/admin/users/"} {
		if resp := e.do(http.MethodGet, path, coo, nil); resp.StatusCode == http.StatusOK {
			t.Errorf("%s: администраторский список отдан не-администратору", path)
		}
	}

	if resp := e.do(http.MethodGet, "/api/admin/users", e.login("cfo"), nil); resp.StatusCode != http.StatusOK {
		t.Errorf("администратору: %d", resp.StatusCode)
	}
}

// Пользователя бота с ролью из старой таблицы можно заблокировать, не выдавая
// ему сперва действующую роль, а разблокировать без неё — нельзя.
func TestBlockUserWithUnknownRole(t *testing.T) {
	e := setup(t)
	e.user("cfo", access.CFO, 0, true)
	cookie := e.login("cfo")

	var id int64
	if err := e.pool.QueryRow(context.Background(),
		`INSERT INTO users (telegram_id, role) VALUES (555, 'viewer') RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}

	tg := int64(555)
	put := func(in oas.UserUpdate) int {
		return e.do(http.MethodPut, "/api/admin/users/"+itoa(id), cookie, in).StatusCode
	}

	if code := put(oas.UserUpdate{TelegramId: &tg, Role: "viewer", Blocked: true}); code != http.StatusOK {
		t.Errorf("блокировка: %d", code)
	}
	if code := put(oas.UserUpdate{TelegramId: &tg, Role: "viewer"}); code != http.StatusBadRequest {
		t.Errorf("разблокировка без роли: %d, ждали 400", code)
	}
	if code := put(oas.UserUpdate{TelegramId: &tg, Role: "boss", Blocked: true}); code != http.StatusBadRequest {
		t.Errorf("блокировка с новой неизвестной ролью: %d, ждали 400", code)
	}
}

// Заведение, проверки, конфликт, блокировка с мгновенным отзывом сессий,
// смена пароля, защита последнего администратора.
func TestAdminUsers(t *testing.T) {
	e := setup(t)
	admin := e.user("cfo", access.CFO, 0, true)
	cookie := e.login("cfo")

	login := "Petrov "
	pw := password
	create := oas.UserCreate{Login: &login, Password: &pw, Role: oas.Coo}

	resp := e.do(http.MethodPost, "/api/admin/users", cookie, create)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create: %d %s", resp.StatusCode, read(resp))
	}

	created := decode[oas.User](t, resp)
	if created.Login == nil || *created.Login != "petrov" || created.HasPassword == nil || !*created.HasPassword {
		t.Errorf("создан: %+v", created)
	}

	if resp = e.do(http.MethodPost, "/api/admin/users", cookie, create); resp.StatusCode != http.StatusConflict {
		t.Errorf("повтор логина: %d", resp.StatusCode)
	}

	invalid := oas.UserCreate{Role: oas.DivisionHead}
	resp = e.do(http.MethodPost, "/api/admin/users", cookie, invalid)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("неверные данные: %d", resp.StatusCode)
	}
	if body := decode[oas.Error](t, resp); body.Problems == nil || len(*body.Problems) < 2 {
		t.Errorf("проблемы не перечислены разом: %+v", body)
	}

	petrov := e.login("petrov")

	// Блокировка — следующий же запрос с его cookie получает 401.
	update := oas.UserUpdate{Login: &login, Role: oas.Coo, Blocked: true}
	if resp = e.do(http.MethodPut, "/api/admin/users/"+itoa(created.Id), cookie, update); resp.StatusCode != http.StatusOK {
		t.Fatalf("block: %d %s", resp.StatusCode, read(resp))
	}
	if resp = e.do(http.MethodGet, "/api/me", petrov, nil); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("заблокированный читает отчёт: %d", resp.StatusCode)
	}

	// Разблокировка и смена пароля: старые сессии мертвы, новый пароль работает.
	update.Blocked = false
	e.do(http.MethodPut, "/api/admin/users/"+itoa(created.Id), cookie, update)
	petrov = e.login("petrov")

	newPw := "another long password"
	resp = e.do(http.MethodPut, "/api/admin/users/"+itoa(created.Id)+"/password", cookie, oas.PasswordSet{Password: newPw})
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("set password: %d %s", resp.StatusCode, read(resp))
	}
	if resp = e.do(http.MethodGet, "/api/me", petrov, nil); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("сессия пережила смену пароля: %d", resp.StatusCode)
	}

	resp = e.do(http.MethodPost, "/api/auth/login", "", oas.LoginRequest{Login: "petrov", Password: newPw})
	if resp.StatusCode != http.StatusOK {
		t.Errorf("новый пароль не принят: %d", resp.StatusCode)
	}

	// Последний администратор не может снять с себя права.
	self := admin.Login.String
	resp = e.do(http.MethodPut, "/api/admin/users/"+itoa(admin.ID), cookie, oas.UserUpdate{Login: &self, Role: oas.Cfo})
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("последний администратор разжалован: %d", resp.StatusCode)
	}

	if resp = e.do(http.MethodPut, "/api/admin/users/999999", cookie, update); resp.StatusCode != http.StatusNotFound {
		t.Errorf("несуществующий пользователь: %d", resp.StatusCode)
	}
}

// Спецификация для сервисов не врёт: каждую её ручку токен открывает, а всё
// админское закрыто и в неё не попало. Токен — администратора: у остальных
// админка закрыта и без этого.
func TestExternalSpecMatchesTokenAccess(t *testing.T) {
	e := setup(t)
	admin := e.user("cfo", access.CFO, 0, true)

	resp := e.do(http.MethodPost, "/api/admin/tokens", e.login("cfo"), oas.TokenCreate{Name: "BI", UserId: admin.ID})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("issue: %d %s", resp.StatusCode, read(resp))
	}
	authorization := "Bearer " + decode[oas.TokenIssued](t, resp).Token

	operations := func(spec []byte) map[string]bool {
		t.Helper()

		var doc struct {
			Paths map[string]map[string]any `yaml:"paths"`
		}
		if err := yaml.Unmarshal(spec, &doc); err != nil {
			t.Fatal(err)
		}

		out := map[string]bool{}
		for path, item := range doc.Paths {
			for method := range item {
				if method != "parameters" {
					out[strings.ToUpper(method)+" "+path] = true
				}
			}
		}

		return out
	}

	status := func(op string) int {
		method, path, _ := strings.Cut(op, " ")
		// Единственная ручка с обязательным параметром.
		if strings.HasSuffix(path, "/export") {
			path += "?format=xlsx"
		}

		return e.bearer(method, strings.ReplaceAll(path, "{id}", "1"), authorization).StatusCode
	}

	external := operations([]byte(read(e.do(http.MethodGet, "/api/external.yaml", "", nil))))
	if len(external) == 0 {
		t.Fatal("спецификация для сервисов пуста")
	}
	for op := range external {
		if code := status(op); code != http.StatusOK {
			t.Errorf("%s есть в спецификации, а по токену отвечает %d", op, code)
		}
	}

	for op := range operations(apispec.OpenAPI) {
		if !strings.Contains(op, " /api/admin/") {
			continue
		}
		if external[op] {
			t.Errorf("%s — админская, а попала в спецификацию", op)
		}
		if code := status(op); code != http.StatusForbidden {
			t.Errorf("%s по токену: %d, ждали 403", op, code)
		}
	}
}

// Токен стороннего сервиса: выпуск один раз, права своего пользователя,
// админка по нему закрыта даже администратору, отзыв и блокировка — сразу.
func TestServiceTokens(t *testing.T) {
	e := setup(t)
	admin := e.user("cfo", access.CFO, 0, true)
	head := e.user("head", access.DivisionHead, e.sales, false)
	cookie := e.login("cfo")

	issue := func(userID int64) oas.TokenIssued {
		t.Helper()

		resp := e.do(http.MethodPost, "/api/admin/tokens", cookie, oas.TokenCreate{Name: "BI", UserId: userID})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("issue: %d %s", resp.StatusCode, read(resp))
		}

		return decode[oas.TokenIssued](t, resp)
	}

	headTok := issue(head.ID)
	if !strings.HasPrefix(headTok.Token, auth.TokenPrefix) || headTok.Info.User.Id != head.ID ||
		headTok.Info.CreatedBy == nil || *headTok.Info.CreatedBy != admin.ID {
		t.Errorf("выпущен: %+v", headTok)
	}

	// Права — пользователя токена: руководитель видит то же, что по cookie.
	byToken := e.bearer(http.MethodGet, "/api/pnl?cols=2026-03", "Bearer "+headTok.Token)
	if byToken.StatusCode != http.StatusOK {
		t.Fatalf("pnl по токену: %d %s", byToken.StatusCode, read(byToken))
	}
	if got, want := codes(decode[oas.PnlReport](t, byToken)), codes(e.pnl(e.login("head"))); got != want {
		t.Errorf("по токену строки %s, по сессии %s", got, want)
	}

	// Админка по токену закрыта даже пользователю с is_admin.
	adminTok := issue(admin.ID)
	if resp := e.bearer(http.MethodGet, "/api/me", "Bearer "+adminTok.Token); resp.StatusCode != http.StatusOK {
		t.Errorf("me по токену администратора: %d", resp.StatusCode)
	}
	for _, path := range []string{"/api/admin/users", "/api/admin/tokens"} {
		if resp := e.bearer(http.MethodGet, path, "Bearer "+adminTok.Token); resp.StatusCode != http.StatusForbidden {
			t.Errorf("%s по токену: %d", path, resp.StatusCode)
		}
	}

	// Заголовок есть — cookie не смотрится: плохой токен с живой cookie — 401.
	for _, h := range []string{"Bearer inv_forged", "Basic abc", "Bearer ", headTok.Token} {
		req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
		req.Header.Set("Authorization", h)
		req.AddCookie(&http.Cookie{Name: handler.CookieName, Value: cookie})

		resp, err := e.app.Test(req, fiber.TestConfig{Timeout: 10 * time.Second})
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("Authorization %q: %d", h, resp.StatusCode)
		}
	}

	// В списке нет самих токенов, но видно последнее использование.
	listResp := e.do(http.MethodGet, "/api/admin/tokens", cookie, nil)
	body := read(listResp)
	if strings.Contains(body, headTok.Token) {
		t.Error("список отдаёт сами токены")
	}
	var list []oas.Token
	if err := json.Unmarshal([]byte(body), &list); err != nil || len(list) != 2 || list[0].LastUsedAt == nil {
		t.Errorf("список: %s", body)
	}

	// Отзыв — следующий запрос 401; повторный отзыв не ошибка.
	path := "/api/admin/tokens/" + itoa(headTok.Info.Id)
	for range 2 {
		if resp := e.do(http.MethodDelete, path, cookie, nil); resp.StatusCode != http.StatusNoContent {
			t.Fatalf("revoke: %d %s", resp.StatusCode, read(resp))
		}
	}
	if resp := e.bearer(http.MethodGet, "/api/me", "Bearer "+headTok.Token); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("отозванный токен пущен: %d", resp.StatusCode)
	}
	if resp := e.do(http.MethodDelete, "/api/admin/tokens/999999", cookie, nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("отзыв несуществующего: %d", resp.StatusCode)
	}

	// Блокировка отзывает токены: разблокировка их не воскрешает.
	headTok = issue(head.ID)
	login := head.Login.String
	update := oas.UserUpdate{Login: &login, Role: oas.DivisionHead, DivisionIds: &[]int32{int32(e.sales)}, Blocked: true}
	if resp := e.do(http.MethodPut, "/api/admin/users/"+itoa(head.ID), cookie, update); resp.StatusCode != http.StatusOK {
		t.Fatalf("block: %d %s", resp.StatusCode, read(resp))
	}
	update.Blocked = false
	if resp := e.do(http.MethodPut, "/api/admin/users/"+itoa(head.ID), cookie, update); resp.StatusCode != http.StatusOK {
		t.Fatalf("unblock: %d %s", resp.StatusCode, read(resp))
	}
	if resp := e.bearer(http.MethodGet, "/api/me", "Bearer "+headTok.Token); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("токен пережил блокировку: %d", resp.StatusCode)
	}

	// Выпуск заблокированному и без имени — 400 со всеми причинами.
	resp := e.do(http.MethodPost, "/api/admin/tokens", cookie, oas.TokenCreate{Name: " ", UserId: 999999})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("неверный выпуск: %d", resp.StatusCode)
	}
	if b := decode[oas.Error](t, resp); b.Problems == nil || len(*b.Problems) != 2 {
		t.Errorf("проблемы: %+v", b)
	}
}

// Неверные колонки — 400 с причиной, а не 500.
func TestPnlBadColumns(t *testing.T) {
	e := setup(t)
	e.user("cfo", access.CFO, 0, true)
	cookie := e.login("cfo")

	for _, q := range []string{"cols=2026-13", "grain=quarter&cols=2026-03", "grain=week", "snapshot=abc"} {
		if resp := e.do(http.MethodGet, "/api/pnl?"+q, cookie, nil); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: %d %s", q, resp.StatusCode, read(resp))
		}
	}

	if resp := e.do(http.MethodGet, "/api/pnl?snapshot=999999", cookie, nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("несуществующий срез: %d", resp.StatusCode)
	}
}

// Дашборд — исключение из границы: ряды по компании одинаковы для всех ролей
// и сходятся с ОПиУ финдира. Без роли — отказ.
func TestDashboardSameForAllRoles(t *testing.T) {
	e := setup(t)
	e.user("cfo", access.CFO, 0, false)
	e.user("head", access.DivisionHead, e.sales, false)

	// Данные стенда — за март 2026; переносятся в последний месяц дашборда, чтобы
	// тест не зависел от даты запуска: пока не закрыт прошлый декабрь, это он.
	now := time.Now()
	year, n := now.Year(), int(now.Month())
	if !period.YearMonths(year-1, 12)[11].Closed(now, 20) {
		year, n = year-1, 12
	}
	month := time.Date(year, time.Month(n), 1, 0, 0, 0, 0, time.UTC)
	if _, err := e.pool.Exec(context.Background(), `UPDATE data SET period = $1`, month); err != nil {
		t.Fatal(err)
	}

	get := func(cookie string) oas.Dashboard {
		resp := e.do(http.MethodGet, "/api/dashboard", cookie, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("dashboard: %d %s", resp.StatusCode, read(resp))
		}

		return decode[oas.Dashboard](t, resp)
	}

	cfo := e.login("cfo")
	d := get(cfo)
	if head := get(e.login("head")); !reflect.DeepEqual(d, head) {
		t.Errorf("руководителю другой дашборд: %+v, финдиру %+v", head, d)
	}

	closed := 0
	for _, m := range period.YearMonths(year, n) {
		if m.Closed(now, 20) {
			closed++
		}
	}
	if len(d.Months) != 12 || !d.Months[n-1].Started || d.Months[11].Started != (n == 12) || d.Months[n-1].Closed != (closed == n) || d.TotalMonths != closed || d.ClosingDays != 20 || !d.Incomplete ||
		len(d.Years) != 3 || d.Years[2] != (oas.DashboardYear{Year: year, HasData: true}) || d.Years[1].HasData {
		t.Fatalf("дашборд: %+v", d)
	}

	want := map[oas.DashboardSeriesCode]string{"revenue": "1700.00", "operating_profit": "1150.00", "net_profit": "1170.00"}
	for _, s := range d.Series {
		if len(s.Years) != 3 {
			t.Fatalf("%s: лет %d", s.Code, len(s.Years))
		}
		if current, previous := s.Years[2], s.Years[1]; len(current.Values) != n || len(previous.Values) != 12 ||
			current.Values[n-1] != want[s.Code] || (current.Total == "0.00") == (closed == n) || previous.Values[n-1] != "0.00" {
			t.Errorf("%s: %+v, текущий месяц ждали %s", s.Code, s, want[s.Code])
		}
	}

	// Диаграмма — за календарный месяц; в начале января данные теста в декабре.
	r := d.DivisionRevenue[len(d.DivisionRevenue)-1]
	if year == now.Year() && (r.Total != "1700.00" || len(r.Divisions) != 2 || r.Divisions[0].Sum != "1000.00" || r.Divisions[1].Name != "ВИ") {
		t.Errorf("выручка подразделений: %+v", r)
	}
	if r.Month != now.Format("2006-01") {
		t.Errorf("месяц диаграммы %s", r.Month)
	}

	// Прошлый декабрь не закрыт (срок заведомо длиннее года) — весь прошлый год.
	e.setSetting("periods", `{"closing_days": 400}`)
	if d = get(cfo); len(d.Series[0].Years[2].Values) != 12 || d.Years[2].Year != now.Year()-1 || d.ClosingDays != 400 {
		t.Errorf("до закрытия декабря: %+v", d)
	}

	if _, err := e.pool.Exec(context.Background(), `UPDATE users SET role = 'viewer' WHERE login = 'cfo'`); err != nil {
		t.Fatal(err)
	}
	if resp := e.do(http.MethodGet, "/api/dashboard", cfo, nil); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("без роли: %d", resp.StatusCode)
	}
}

func (e *env) transactions(cookie, query string) oas.TransactionPage {
	e.t.Helper()

	resp := e.do(http.MethodGet, "/api/transactions?"+query, cookie, nil)
	if resp.StatusCode != http.StatusOK {
		e.t.Fatalf("transactions %s: %d %s", query, resp.StatusCode, read(resp))
	}

	return decode[oas.TransactionPage](e.t, resp)
}

const march = "from=2026-03-01&to=2026-04-01"

// Расшифровка: у каждой роли каждая сумма отчёта — строка, итог, узел раскрытия,
// неразмеченная статья — равна сумме своих проводок.
func TestTransactionsExplainPnl(t *testing.T) {
	e := setup(t)
	e.user("cfo", access.CFO, 0, false)
	e.user("admin", access.COO, 0, true)
	e.user("coo", access.COO, 0, false)
	e.user("head", access.DivisionHead, e.sales, false)

	// Незаполненная аналитика: узел «без подразделения» и проводка без статьи.
	if _, err := e.pool.Exec(context.Background(), `
		INSERT INTO data (snapshot_id, period, item_id, division_id, sum_dash)
		SELECT d.snapshot_id, d.period, i.item_id, i.division_id, i.sum
		FROM (SELECT snapshot_id, period FROM data LIMIT 1) d,
		     (SELECT (SELECT id FROM items WHERE name = 'произв. расходы') item_id, NULL::int division_id, -11.25 sum
		      UNION ALL SELECT NULL, (SELECT id FROM divisions WHERE name = 'отдел продаж'), 3.5) i`); err != nil {
		t.Fatal(err)
	}

	for _, login := range []string{"cfo", "admin", "coo", "head"} {
		cookie := e.login(login)
		checked := 0

		check := func(filter, want string) {
			t.Helper()

			sum := new(big.Rat)
			page := e.transactions(cookie, march+filter)
			for _, tx := range page.Items {
				v, ok := new(big.Rat).SetString(*tx.SumDash)
				if !ok {
					t.Fatalf("сумма %q", *tx.SumDash)
				}
				sum.Add(sum, v)
			}

			if got := sum.FloatString(2); got != want {
				t.Errorf("%s, отбор %s: проводок на %s, в отчёте %s", login, filter, got, want)
			}
			if page.Total == nil || page.Total.SumDash != want || page.Total.Count != int64(len(page.Items)) {
				t.Errorf("%s, отбор %s: итог %+v, ждали %d на %s", login, filter, page.Total, len(page.Items), want)
			}
			checked++
		}

		var walk func(filter string, nodes *[]oas.PnlNode)
		walk = func(filter string, nodes *[]oas.PnlNode) {
			if nodes == nil {
				return
			}
			for _, n := range *nodes {
				var id int64
				if n.Id != nil {
					id = int64(*n.Id)
				}

				f := filter + "&" + string(n.Dim) + "=" + itoa(id)
				check(f, n.Values[0])
				walk(f, n.Children)
			}
		}

		resp := e.do(http.MethodGet, "/api/pnl?cols=2026-03", cookie, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("pnl: %d %s", resp.StatusCode, read(resp))
		}

		report := decode[oas.PnlReport](t, resp)
		for _, l := range report.Lines {
			check("&line="+l.Code, l.Values[0])
			walk("&line="+l.Code, l.Children)
		}
		if report.Unmapped != nil {
			for _, u := range *report.Unmapped {
				check("&item="+itoa(int64(u.ItemIds[0])), u.Values[0])
			}
		}
		if checked < 7 {
			t.Errorf("%s: проверено всего %d сумм", login, checked)
		}
	}

	// Строка за границей роли и несуществующая отвергаются одинаково.
	for _, code := range []string{"2", "99"} {
		resp := e.do(http.MethodGet, "/api/transactions?"+march+"&line="+code, e.login("head"), nil)
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("строка %s руководителю: %d, ждали 400", code, resp.StatusCode)
		}
	}
}

// sums — статьи и суммы страницы; порядок выдачи — порядок загрузки.
func sums(items []oas.Transaction) string {
	out := make([]string, len(items))
	for i, t := range items {
		item := "—"
		if t.Item != nil {
			item = t.Item.Name
		}
		out[i] = item + " " + *t.SumDash
	}

	return strings.Join(out, "; ")
}

// Детальные данные режет та же граница, что и отчёт: статьи видимых
// разделов, руководителю — своё подразделение, неразмеченные — администратору.
// Финдиру — вся таблица, вместе с исключёнными из ОПиУ переводами.
func TestTransactionsPolicyPerRole(t *testing.T) {
	e := setup(t)
	e.user("cfo", access.CFO, 0, false)
	e.user("admin", access.COO, 0, true)
	e.user("coo", access.COO, 0, false)
	e.user("head", access.DivisionHead, e.sales, false)

	coo := "доходы 1000.00; доходы 700.00; произв. расходы -300.00; произв. расходы -200.00; админ. расходы -50.00"
	cfo := coo + "; прочие доходы 20.00; дивиденды -100.00; новая статья 5.00; перевод 400.00"
	want := map[string]string{
		"head":  "доходы 1000.00; произв. расходы -300.00",
		"coo":   coo,
		"cfo":   cfo,
		"admin": coo + "; новая статья 5.00",
	}
	wantDicts := map[string]string{
		"head":  "доходы[курсы] произв. расходы[аренда] | отдел продаж",
		"coo":   "админ. расходы[аренда] доходы[курсы] произв. расходы[аренда] | ВИ,отдел продаж,руководство",
		"cfo":   "админ. расходы[аренда] дивиденды[учредитель] доходы[курсы] новая статья[] перевод[] произв. расходы[аренда] прочие доходы[проценты] | ВИ,отдел продаж,руководство",
		"admin": "админ. расходы[аренда] доходы[курсы] новая статья[] произв. расходы[аренда] | ВИ,отдел продаж,руководство",
	}

	for login, w := range want {
		cookie := e.login(login)

		page := e.transactions(cookie, march)
		if got := sums(page.Items); got != w {
			t.Errorf("%s видит %q, ждали %q", login, got, w)
		}
		if page.NextCursor != nil {
			t.Errorf("%s: курсор на единственной странице", login)
		}

		resp := e.do(http.MethodGet, "/api/dictionaries", cookie, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("dictionaries: %d %s", resp.StatusCode, read(resp))
		}
		if got := dicts(decode[oas.Dictionaries](t, resp)); got != wantDicts[login] {
			t.Errorf("%s: справочники %q, ждали %q", login, got, wantDicts[login])
		}
	}

	// Отбор не расширяет границу: чужое подразделение — пусто.
	var vi int64
	if err := e.pool.QueryRow(context.Background(), `SELECT id FROM divisions WHERE name = 'ВИ'`).Scan(&vi); err != nil {
		t.Fatal(err)
	}
	if got := e.transactions(e.login("head"), march+"&division="+itoa(vi)); len(got.Items) != 0 {
		t.Errorf("руководитель получил чужое подразделение: %s", sums(got.Items))
	}
	if got := sums(e.transactions(e.login("cfo"), march+"&division="+itoa(vi)).Items); got != "доходы 700.00; произв. расходы -200.00" {
		t.Errorf("отбор по подразделению: %s", got)
	}
}

func dicts(d oas.Dictionaries) string {
	names := func(refs []oas.Ref) string {
		out := make([]string, len(refs))
		for i, r := range refs {
			out[i] = r.Name
		}

		return strings.Join(out, ",")
	}

	items := make([]string, len(d.Items))
	for i, it := range d.Items {
		items[i] = it.Name + "[" + names(it.SubItems) + "]"
	}

	return strings.Join(items, " ") + " | " + names(d.Divisions)
}

// Обход по курсору собирает ровно то же, что одна большая страница, даже
// если посреди обхода загрузился новый срез.
func TestTransactionsPaging(t *testing.T) {
	e := setup(t)
	e.user("cfo", access.CFO, 0, true)
	cookie := e.login("cfo")

	whole := e.transactions(cookie, march)

	var got []oas.Transaction
	query := march + "&limit=3"
	for page := 0; ; page++ {
		if page > 5 {
			t.Fatal("обход не кончается")
		}

		p := e.transactions(cookie, query)
		got = append(got, p.Items...)

		if p.Snapshot.Id != whole.Snapshot.Id {
			t.Fatalf("страница %d из среза %d, обход начат по %d", page, p.Snapshot.Id, whole.Snapshot.Id)
		}
		// Итог — по всему отбору, а не по странице, и только на первой.
		if (page == 0) != (p.Total != nil) || (page == 0 && *p.Total != *whole.Total) {
			t.Errorf("страница %d: итог %+v", page, p.Total)
		}
		if p.NextCursor == nil {
			break
		}
		if page == 0 {
			publish(t, e.pool)
		}

		// Период и срез можно не повторять: они в курсоре.
		query = "limit=3&cursor=" + *p.NextCursor
	}

	if sums(got) != sums(whole.Items) {
		t.Errorf("по страницам %q, целиком %q", sums(got), sums(whole.Items))
	}

	if now := e.transactions(cookie, march); now.Snapshot.Id == whole.Snapshot.Id {
		t.Error("новый обход не перешёл на новый срез")
	}

	cur := *e.transactions(cookie, march+"&limit=1").NextCursor
	for _, q := range []string{
		"cursor=garbage", "cursor=" + cur + "&from=2026-01-01&to=2026-02-01", "cursor=" + cur + "&snapshot=999999",
		"from=2026-03-01", "from=2026-04-01&to=2026-03-01", "from=март&to=апрель",
		"limit=0", "limit=1001", "item=abc",
	} {
		if resp := e.do(http.MethodGet, "/api/transactions?"+q, cookie, nil); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: %d %s", q, resp.StatusCode, read(resp))
		}
	}

	for _, path := range []string{"/api/transactions", "/api/dictionaries"} {
		if resp := e.do(http.MethodGet, path+"?snapshot=999999", cookie, nil); resp.StatusCode != http.StatusNotFound {
			t.Errorf("%s: несуществующий срез: %d", path, resp.StatusCode)
		}
	}
}

func itoa(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}

// TestSettings — правка через API действует на вход и отчёт сразу и не задевает
// соседние разделы.
func TestSettings(t *testing.T) {
	e := setup(t)
	e.user("cfo", access.CFO, 0, true)
	e.user("founder", access.Founder, 0, false)
	cookie := e.login("cfo")

	// Исходные строки вернутся после теста.
	e.setSetting("periods", `{"closing_days": 20}`)
	e.setSetting("pnl", `{"default_months": 6, "max_columns": 12}`)
	e.setSetting("closed_reports", `{"excluded_items": ["перевод"]}`)

	const path = "/api/admin/settings"
	if code := e.do(http.MethodPatch, path, e.login("founder"), map[string]any{"closing_days": 1}).StatusCode; code != http.StatusForbidden {
		t.Errorf("не администратор: %d, ждали 403", code)
	}

	got := decode[oas.Settings](t, e.do(http.MethodGet, path, cookie, nil))
	if got.ClosingDays != 20 || got.Pnl.MaxColumns != 12 || got.Auth.SessionTtlDays != 90 {
		t.Errorf("настройки: %+v", got)
	}
	if !slices.Contains(got.Items, oas.SettingsItem{Name: "перевод", Excluded: true}) || !slices.Contains(got.Items, oas.SettingsItem{Name: "доходы"}) {
		t.Errorf("статьи: %+v", got.Items)
	}

	resp := e.do(http.MethodPatch, path, cookie, map[string]any{
		"pnl": map[string]int{"default_months": 2, "max_columns": 3}, "excluded_items": []string{"доходы"},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("сохранение: %d %s", resp.StatusCode, read(resp))
	}
	got = decode[oas.Settings](t, resp)
	if got.ClosingDays != 20 || got.Pnl.DefaultMonths != 2 || !slices.Contains(got.Items, oas.SettingsItem{Name: "доходы", Excluded: true}) ||
		slices.Contains(got.Items, oas.SettingsItem{Name: "перевод", Excluded: true}) {
		t.Errorf("после сохранения: %+v", got)
	}
	if r := decode[oas.PnlReport](t, e.do(http.MethodGet, "/api/pnl", cookie, nil)); r.MaxColumns != 3 || len(r.Columns) != 2 {
		t.Errorf("отчёт: max_columns=%d, колонок %d, ждали 3 и 2", r.MaxColumns, len(r.Columns))
	}

	// Верный раздел рядом с неверным не записывается.
	resp = e.do(http.MethodPatch, path, cookie, map[string]any{"closing_days": 5, "excluded_items": []string{"опечатка"}})
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("неизвестная статья: %d, ждали 400", resp.StatusCode)
	}
	if got = decode[oas.Settings](t, e.do(http.MethodGet, path, cookie, nil)); got.ClosingDays != 20 {
		t.Errorf("срок после отказа: %d, ждали прежние 20", got.ClosingDays)
	}

	var description string
	if err := e.pool.QueryRow(context.Background(), `SELECT description FROM settings WHERE key = 'pnl'`).Scan(&description); err != nil || description == "" {
		t.Errorf("описание строки потеряно: %q %v", description, err)
	}
}

// restoreStructure возвращает структуру ОПиУ после теста: TRUNCATE в setup её не трогает.
func (e *env) restoreStructure() {
	e.t.Helper()

	ctx := context.Background()

	original, err := repository.NewReader(e.pool).PnlStructure(ctx)
	if err != nil {
		e.t.Fatal(err)
	}

	e.t.Cleanup(func() {
		err := repository.NewUsers(e.pool).UpdatePnlStructure(ctx, func(current pnl.Structure) (pnl.Structure, error) {
			// Удалённую тестом строку база заводит заново, под новым id.
			for i, l := range original.Lines {
				if slices.ContainsFunc(current.Lines, func(c pnl.Line) bool { return c.ID == l.ID }) {
					continue
				}

				fresh := -l.ID
				original.Lines[i].ID = fresh
				for name, line := range original.Items {
					if line != nil && *line == l.ID {
						original.Items[name] = &fresh
					}
				}
			}

			return original, nil
		})
		if err != nil {
			e.t.Errorf("структура не восстановлена: %v", err)
		}
	})
}

func TestPnlStructureEdit(t *testing.T) {
	e := setup(t)
	e.restoreStructure()
	e.user("cfo", access.CFO, 0, true)
	e.user("founder", access.Founder, 0, false)
	cookie := e.login("cfo")

	const path = "/api/admin/pnl-structure"
	if code := e.do(http.MethodGet, path, e.login("founder"), nil).StatusCode; code != http.StatusForbidden {
		t.Errorf("не администратор: %d, ждали 403", code)
	}

	s := decode[oas.PnlStructure](t, e.do(http.MethodGet, path, cookie, nil))
	if len(s.Lines) != 17 || !slices.Contains(s.Items, oas.PnlStructureItem{Name: "новая статья", Status: oas.PnlStructureItemStatusUnmapped}) {
		t.Fatalf("структура: %+v", s)
	}

	// Раздел 7.4 удалён, 5.2 и 5.3 меняются номерами и местами, новая статья — в новом разделе
	// перед чистой прибылью.
	d := oas.PnlStructureDraft{Version: s.Version}
	for _, it := range s.Items {
		switch {
		case it.Name == "новая статья":
			section := "5.4"
			it.Status, it.Section = oas.PnlStructureItemStatusSection, &section
		case it.Section != nil && *it.Section == "7.4":
			continue
		case it.Section != nil && *it.Section == "5.2":
			section := "5.3"
			it.Section = &section
		case it.Section != nil && *it.Section == "5.3":
			section := "5.2"
			it.Section = &section
		}
		d.Items = append(d.Items, it)
	}
	for _, l := range s.Lines {
		switch l.Code {
		case "7.4":
			continue
		case "5.2":
			l.Code = "5.3"
		case "5.3":
			l.Code = "5.2"
		case "6":
			d.Lines = append(d.Lines, oas.PnlStructureLine{Code: "5.4", Title: "Новый раздел", Kind: oas.PnlStructureLineKindSection, Expand: []oas.PnlDim{"division"}})
		}
		d.Lines = append(d.Lines, l)
	}
	d.Lines[8], d.Lines[9] = d.Lines[9], d.Lines[8]

	if _, err := e.pool.Exec(context.Background(), `UPDATE data SET period = date_trunc('year', now())`); err != nil {
		t.Fatal(err)
	}

	resp := e.do(http.MethodPost, path+"/preview", cookie, d)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("предпросмотр: %d %s", resp.StatusCode, read(resp))
	}
	p := decode[oas.PnlStructurePreview](t, resp)
	i := slices.IndexFunc(p.Lines, func(l oas.PnlLineChange) bool { return l.Code == "6" })
	if !p.HasFigures || p.Limited || p.Lines[i].Before[1] != "1170.00" || p.Lines[i].After[1] != "1175.00" ||
		p.UnmappedBefore[1] != "5.00" || p.UnmappedAfter[1] != "0.00" || len(p.Access) != 1 {
		t.Errorf("предпросмотр: %+v", p)
	}
	if again := decode[oas.PnlStructure](t, e.do(http.MethodGet, path, cookie, nil)); again.Version != s.Version {
		t.Error("предпросмотр изменил структуру")
	}

	resp = e.do(http.MethodPut, path, cookie, d)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("сохранение: %d %s", resp.StatusCode, read(resp))
	}
	saved := decode[oas.PnlStructure](t, resp)
	if len(saved.Lines) != 17 || saved.Lines[8].Code != "5.2" || *saved.Lines[8].Id != *s.Lines[9].Id || saved.Version == s.Version {
		t.Errorf("сохранено: %+v", saved.Lines)
	}

	year := time.Now().Format("2006")
	r := decode[oas.PnlReport](t, e.do(http.MethodGet, "/api/pnl?grain=year&cols="+year, cookie, nil))
	i = slices.IndexFunc(r.Lines, func(l oas.PnlLine) bool { return l.Code == "5.4" })
	if i < 0 || r.Lines[i].Values[0] != "5.00" || r.Lines[i+1].Values[0] != "1175.00" || r.Incomplete != (len(*r.Unmapped) > 0) {
		t.Errorf("отчёт после сохранения: %+v", r.Lines)
	}

	// Повтор со старой версией не затирает сохранённое.
	if code := e.do(http.MethodPut, path, cookie, d).StatusCode; code != http.StatusConflict {
		t.Errorf("устаревшая версия: %d, ждали 409", code)
	}
	d.Version, d.Lines = saved.Version, saved.Lines[1:]
	if code := e.do(http.MethodPut, path, cookie, d).StatusCode; code != http.StatusBadRequest {
		t.Errorf("удаление защищённой строки: %d, ждали 400", code)
	}
}

// Файл режет та же граница, что и таблицу, и в нём все строки, а не страница.
func TestTransactionsExport(t *testing.T) {
	e := setup(t)
	e.user("cfo", access.CFO, 0, false)
	e.user("head", access.DivisionHead, e.sales, false)

	get := func(login, query string) *http.Response {
		return e.do(http.MethodGet, "/api/transactions/export?"+query, e.login(login), nil)
	}

	for login, want := range map[string]string{
		"cfo":  "[[Сумма Статья] [1,000.00 доходы] [700.00 доходы] [-300.00 произв. расходы] [-200.00 произв. расходы] [-50.00 админ. расходы] [20.00 прочие доходы] [-100.00 дивиденды] [5.00 новая статья] [400.00 перевод]]",
		"head": "[[Сумма Статья] [1,000.00 доходы] [-300.00 произв. расходы]]",
	} {
		resp := get(login, march+"&format=xlsx&fields=item,sum_dash")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d %s", login, resp.StatusCode, read(resp))
		}
		if d := resp.Header.Get("Content-Disposition"); d != `attachment; filename="provodki_2026-03-01_2026-03-31.xlsx"` {
			t.Errorf("имя файла: %s", d)
		}

		f, err := excelize.OpenReader(strings.NewReader(read(resp)))
		if err != nil {
			t.Fatal(err)
		}

		rows, err := f.GetRows("Проводки")
		if err != nil || fmt.Sprint(rows) != want {
			t.Errorf("%s: %v, ждали %s (%v)", login, rows, want, err)
		}
	}

	resp := get("head", march+"&format=pdf&item=0,999999&gaps=true")
	if body := read(resp); resp.StatusCode != http.StatusOK || !strings.HasPrefix(body, "%PDF") || resp.Header.Get("Content-Type") != "application/pdf" {
		t.Errorf("pdf: %d %.40q", resp.StatusCode, body)
	}

	for query, status := range map[string]int{
		march: http.StatusBadRequest, "format=doc": http.StatusBadRequest, "format=pdf&fields=secret": http.StatusBadRequest,
		"format=pdf&from=2026-03-01": http.StatusBadRequest, "format=pdf&line=99": http.StatusBadRequest,
		"format=xlsx&snapshot=999999": http.StatusNotFound,
	} {
		if resp := get("cfo", query); resp.StatusCode != status {
			t.Errorf("%s: %d, ждали %d", query, resp.StatusCode, status)
		}
	}
}

// Отчёт подразделения: своя прибыль, раскрытие сразу до подстатей, каждая сумма
// сходится с проводками; руководителю чужое подразделение — нули, а не цифры.
func TestPnlByDivision(t *testing.T) {
	e := setup(t)
	e.user("cfo", access.CFO, 0, false)
	e.user("coo", access.COO, 0, false)
	e.user("head", access.DivisionHead, e.sales, false)

	var vi, office int64
	if err := e.pool.QueryRow(context.Background(), `
		SELECT (SELECT id FROM divisions WHERE name = 'ВИ'), (SELECT id FROM divisions WHERE name = 'руководство')`).Scan(&vi, &office); err != nil {
		t.Fatal(err)
	}

	get := func(login string, division int64) oas.PnlReport {
		t.Helper()

		resp := e.do(http.MethodGet, "/api/pnl?cols=2026-03&division="+itoa(division), e.login(login), nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d %s", login, resp.StatusCode, read(resp))
		}

		return decode[oas.PnlReport](t, resp)
	}

	for _, c := range []struct {
		login            string
		division         int64
		last, lines, all string
	}{
		{"cfo", vi, "500.00", "1.3", "200.00"},
		// Все проводки руководства — ниже валовой прибыли.
		{"cfo", office, "0.00", "1.3", "0.00"},
		{"coo", vi, "500.00", "1.3", "200.00"},
		{"head", e.sales, "700.00", "1.3", "300.00"},
		{"head", vi, "0.00", "1.3", "0.00"},
	} {
		r := get(c.login, c.division)
		if got := codes(r); got != "1.1,1.2,1.3,1" {
			t.Errorf("%s: строки %s, ждали по валовую прибыль", c.login, got)
		}
		if got := r.Lines[len(r.Lines)-1].Values[0]; got != c.last {
			t.Errorf("%s, подразделение %d: последняя строка %s, ждали %s", c.login, c.division, got, c.last)
		}
		if r.Expenses == nil || strings.Join(r.Expenses.Lines, ",") != c.lines || r.Expenses.Total[0] != c.all {
			t.Errorf("%s, подразделение %d: расходы %+v", c.login, c.division, r.Expenses)
		}

		cookie := e.login(c.login)
		for _, l := range r.Lines {
			if l.Children == nil {
				continue
			}
			for _, n := range *l.Children {
				var id int64
				if n.Id != nil {
					id = int64(*n.Id)
				}

				page := e.transactions(cookie, march+"&line="+l.Code+"&division="+itoa(c.division)+"&sub_item="+itoa(id))
				if n.Dim != oas.PnlDimSubItem || n.Children != nil || page.Total.SumDash != n.Values[0] {
					t.Errorf("%s, %s → %s: %+v, проводок на %s", c.login, l.Code, n.Name, n, page.Total.SumDash)
				}
			}
		}
	}

	if r := e.pnl(e.login("cfo")); r.Expenses != nil {
		t.Error("расходы в отчёте по компании")
	}
	for _, id := range []string{"0", "-1", "x"} {
		if code := e.do(http.MethodGet, "/api/pnl?division="+id, e.login("cfo"), nil).StatusCode; code != http.StatusBadRequest {
			t.Errorf("division=%s: %d, ждали 400", id, code)
		}
	}
}

// Справочник по строке отчёта: в списке подразделений страницы «Подразделение» нет
// тех, у кого до валовой прибыли пусто; закрытая строка — ошибка.
func TestDictionariesByLine(t *testing.T) {
	e := setup(t)
	e.user("cfo", access.CFO, 0, false)
	e.user("head", access.DivisionHead, e.sales, false)

	for _, c := range []struct{ login, line, want string }{
		{"cfo", "1", "ВИ, отдел продаж"},
		{"cfo", "2", "руководство"},
		{"head", "1", "отдел продаж"},
	} {
		resp := e.do(http.MethodGet, "/api/dictionaries?line="+c.line, e.login(c.login), nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s, строка %s: %d %s", c.login, c.line, resp.StatusCode, read(resp))
		}

		var names []string
		for _, d := range decode[oas.Dictionaries](t, resp).Divisions {
			names = append(names, d.Name)
		}
		if got := strings.Join(names, ", "); got != c.want {
			t.Errorf("%s, строка %s: %s, ждали %s", c.login, c.line, got, c.want)
		}
	}

	for login, line := range map[string]string{"cfo": "99", "head": "2"} {
		if code := e.do(http.MethodGet, "/api/dictionaries?line="+line, e.login(login), nil).StatusCode; code != http.StatusBadRequest {
			t.Errorf("%s, строка %s: %d, ждали 400", login, line, code)
		}
	}
}

// Руководитель двух подразделений: вместе — сумма, по отдельности — каждое, третьего
// нет нигде. Снятое подразделение закрывается сразу, без нового входа.
func TestHeadOfSeveralDivisions(t *testing.T) {
	e := setup(t)
	e.user("cfo", access.CFO, 0, true)
	admin := e.login("cfo")

	ids := map[string]int32{}
	for _, d := range decode[[]oas.Ref](t, e.do(http.MethodGet, "/api/admin/divisions", admin, nil)) {
		ids[d.Name] = d.Id
	}

	login, pass := "head", password
	in := oas.UserCreate{Login: &login, Password: &pass, Role: oas.DivisionHead, DivisionIds: &[]int32{}}
	if code := e.do(http.MethodPost, "/api/admin/users", admin, in).StatusCode; code != http.StatusBadRequest {
		t.Errorf("руководитель без подразделений: %d, ждали 400", code)
	}

	// Повтор в списке — не ошибка.
	in.DivisionIds = &[]int32{ids["отдел продаж"], ids["ВИ"], ids["ВИ"]}
	resp := e.do(http.MethodPost, "/api/admin/users", admin, in)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("создание: %d %s", resp.StatusCode, read(resp))
	}
	head := decode[oas.User](t, resp)

	names := func(refs []oas.Ref) string {
		out := []string{}
		for _, r := range refs {
			out = append(out, r.Name)
		}
		slices.Sort(out)

		return strings.Join(out, ", ")
	}
	const both = "ВИ, отдел продаж"

	cookie, me := e.loginAs("head")
	if me.Divisions == nil || names(*me.Divisions) != both || names(head.Divisions) != both {
		t.Errorf("подразделения: я %+v, список %+v", me.Divisions, head.Divisions)
	}
	if got := decode[oas.Me](t, e.do(http.MethodGet, "/api/me", admin, nil)); got.Divisions != nil {
		t.Errorf("у финдира граница по подразделениям: %+v", got.Divisions)
	}

	gross := func(query string) string {
		t.Helper()

		r := decode[oas.PnlReport](t, e.do(http.MethodGet, "/api/pnl?cols=2026-03"+query, cookie, nil))

		return r.Lines[len(r.Lines)-1].Values[0]
	}
	one := func(name string) string { return "&division=" + itoa(int64(ids[name])) }

	// 1000 − 300 и 700 − 200.
	for query, want := range map[string]string{
		"": "1200.00", one("отдел продаж"): "700.00", one("ВИ"): "500.00", one("руководство"): "0.00",
	} {
		if got := gross(query); got != want {
			t.Errorf("валовая %q: %s, ждали %s", query, got, want)
		}
	}

	if d := decode[oas.Dictionaries](t, e.do(http.MethodGet, "/api/dictionaries", cookie, nil)); names(d.Divisions) != both {
		t.Errorf("справочник: %+v", d.Divisions)
	}
	if page := e.transactions(cookie, march); page.Total.Count != 4 {
		t.Errorf("проводок %d, ждали 4", page.Total.Count)
	}
	if page := e.transactions(cookie, march+one("руководство")); page.Total.Count != 0 {
		t.Errorf("чужих проводок %d", page.Total.Count)
	}

	update := func(role oas.Role, divisions ...int32) oas.User {
		t.Helper()

		resp := e.do(http.MethodPut, "/api/admin/users/"+itoa(head.Id), admin, oas.UserUpdate{Login: &login, Role: role, DivisionIds: &divisions})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("правка: %d %s", resp.StatusCode, read(resp))
		}

		return decode[oas.User](t, resp)
	}

	if u := update(oas.DivisionHead, ids["ВИ"]); names(u.Divisions) != "ВИ" || gross("") != "500.00" {
		t.Errorf("после снятия подразделения: %+v, валовая %s", u.Divisions, gross(""))
	}
	if u := update(oas.Coo); len(u.Divisions) != 0 {
		t.Errorf("опердир с подразделениями: %+v", u.Divisions)
	}
}
