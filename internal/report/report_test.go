package report

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guregu/null/v6"
	"github.com/jackc/pgx/v5/pgtype"

	"investudy_bot/internal/access"
	"investudy_bot/internal/lib/money"
	"investudy_bot/internal/lib/period"
	"investudy_bot/internal/lib/snapshot"
	"investudy_bot/internal/model"
	"investudy_bot/internal/pnl"
	"investudy_bot/internal/repository"
)

// readerStub подменяет репозиторий: сервис отвечает за выбор версии и за
// подготовку исключений, и проверять это удобнее без базы.
type readerStub struct {
	snapshots []model.Snapshot
	settings  model.ClosedReportsSettings
	rows      []model.ReportRow

	structure *pnl.Structure

	facts []pnl.Fact
	txs   []model.Transaction

	gotScope  model.TransactionScope
	gotFilter model.TransactionFilter
	gotAfter  *model.TransactionKey

	pnlCfg     model.PnlSettings
	pnlMissing bool
	periodCfg  model.PeriodSettings

	gotSnapshot  int64
	gotCols      []period.Range
	gotDivisions model.Divisions
	gotFrom      time.Time
	gotTo        time.Time
	gotExcluded  []string
}

func (r *readerStub) ListSnapshots(context.Context, int) ([]model.Snapshot, error) {
	return r.snapshots, nil
}

func (r *readerStub) SnapshotByID(_ context.Context, id int64) (model.Snapshot, error) {
	for _, s := range r.snapshots {
		if s.ID == id {
			return s, nil
		}
	}

	return model.Snapshot{}, repository.ErrNotFound
}

func (r *readerStub) PnlSettings(context.Context) (model.PnlSettings, error) {
	if r.pnlMissing {
		return model.PnlSettings{}, repository.ErrSettingNotFound
	}

	return r.pnlCfg, nil
}

func (r *readerStub) PeriodSettings(context.Context) (model.PeriodSettings, error) {
	return r.periodCfg, nil
}

func (r *readerStub) PnlStructure(context.Context) (pnl.Structure, error) {
	if r.structure != nil {
		return *r.structure, nil
	}

	line := int32(1)

	return pnl.Structure{
		Lines: []pnl.Line{
			{ID: 1, Code: "1.1", Kind: pnl.Section, Sort: 10},
			{ID: 2, Code: "1", Kind: pnl.Total, Sort: 20},
			{ID: 3, Code: "2", Kind: pnl.Section, Sort: 30},
		},
		Items: map[string]*int32{"доходы": &line},
	}, nil
}

func (r *readerStub) PnlFacts(
	_ context.Context, snapshotID int64, cols []period.Range, divisions model.Divisions,
) ([]pnl.Fact, error) {
	r.gotSnapshot, r.gotCols, r.gotDivisions = snapshotID, cols, divisions

	if !divisions.All && len(divisions.IDs) == 0 {
		return nil, nil
	}

	return r.facts, nil
}

func (r *readerStub) ClosedReportsSettings(context.Context) (model.ClosedReportsSettings, error) {
	return r.settings, nil
}

func (r *readerStub) ClosedReport(
	_ context.Context, snapshotID int64, scope model.TransactionScope, from, to time.Time, excluded []string,
) ([]model.ReportRow, error) {
	r.gotSnapshot, r.gotScope, r.gotFrom, r.gotTo, r.gotExcluded = snapshotID, scope, from, to, excluded

	return r.rows, nil
}

func (r *readerStub) Items(context.Context) ([]pnl.Ref, error) {
	return []pnl.Ref{{ID: 10, Name: "Доходы"}, {ID: 11, Name: "новая"}}, nil
}

func (r *readerStub) Transactions(
	_ context.Context, snapshotID int64, scope model.TransactionScope, f model.TransactionFilter,
	after *model.TransactionKey, limit int,
) ([]model.Transaction, error) {
	r.gotSnapshot, r.gotScope, r.gotFilter, r.gotAfter = snapshotID, scope, f, after

	return r.txs[:min(limit, len(r.txs))], nil
}

func (r *readerStub) TransactionsTotal(
	context.Context, int64, model.TransactionScope, model.TransactionFilter,
) (model.TransactionsTotal, error) {
	return model.TransactionsTotal{}, nil
}

func (r *readerStub) Analytics(context.Context, int64, model.TransactionScope) ([]model.Analytics, error) {
	return nil, nil
}

func num(t *testing.T, s string) pgtype.Numeric {
	t.Helper()

	var n pgtype.Numeric
	if err := n.Scan(s); err != nil {
		t.Fatalf("scan %q: %v", s, err)
	}

	return n
}

func snap(id int64, rows int64) model.Snapshot {
	return model.Snapshot{ID: id, RowCount: null.IntFrom(rows)}
}

func now() time.Time {
	return time.Date(2026, time.September, 2, 12, 0, 0, 0, time.FixedZone("Asia/Almaty", 5*60*60))
}

func TestClosedUsesLatestSnapshotAndPeriodBounds(t *testing.T) {
	reader := &readerStub{
		snapshots: []model.Snapshot{snap(142, 70000), snap(141, 69000)},
		settings:  model.ClosedReportsSettings{ExcludedItems: []string{"Пополнение", " перевод "}},
		rows: []model.ReportRow{
			{Division: "Алматы", Item: "Аренда", SubItem: "Офис", Debet: num(t, "1000.00"), Credit: num(t, "0.50")},
			{Division: "Астана", Item: "Аренда", SubItem: "Офис", Debet: num(t, "0.05"), Credit: num(t, "10.00")},
		},
	}

	rep, err := New(reader).Closed(context.Background(), access.Full(), period.PreviousMonth, now())
	if err != nil {
		t.Fatalf("Closed: %v", err)
	}

	if reader.gotSnapshot != 142 {
		t.Errorf("snapshot = %d, want 142", reader.gotSnapshot)
	}
	if rep.Stale {
		t.Error("отчёт по новейшему срезу помечен устаревшим")
	}
	if rep.Title != "Август 2026" {
		t.Errorf("Title = %q, want %q", rep.Title, "Август 2026")
	}

	const layout = "2006-01-02"
	if got := reader.gotFrom.Format(layout); got != "2026-08-01" {
		t.Errorf("from = %s, want 2026-08-01", got)
	}
	if got := reader.gotTo.Format(layout); got != "2026-09-01" {
		t.Errorf("to = %s, want 2026-09-01", got)
	}

	// Исключения обязаны доехать до запроса в нижнем регистре и без пробелов:
	// сравнение в SQL идёт через lower(), а лишний пробел его сорвёт.
	want := []string{"пополнение", "перевод"}
	if len(reader.gotExcluded) != len(want) {
		t.Fatalf("excluded = %v, want %v", reader.gotExcluded, want)
	}
	for i := range want {
		if reader.gotExcluded[i] != want[i] {
			t.Errorf("excluded[%d] = %q, want %q", i, reader.gotExcluded[i], want[i])
		}
	}

	if got := money.Format(rep.TotalDebet); got != "1 000,05" {
		t.Errorf("TotalDebet = %q, want %q", got, "1 000,05")
	}
	if got := money.Format(rep.TotalCredit); got != "10,50" {
		t.Errorf("TotalCredit = %q, want %q", got, "10,50")
	}
}

// Главный случай ради которого заведён snapshot.Latest: последний прогон
// парсера записал пустую версию, отчёт обязан показать предыдущую и сказать
// об этом.
func TestClosedFallsBackToPreviousSnapshot(t *testing.T) {
	reader := &readerStub{
		snapshots: []model.Snapshot{snap(143, 0), snap(142, 70000)},
	}

	rep, err := New(reader).Closed(context.Background(), access.Full(), period.CurrentMonth, now())
	if err != nil {
		t.Fatalf("Closed: %v", err)
	}

	if reader.gotSnapshot != 142 {
		t.Errorf("snapshot = %d, want 142", reader.gotSnapshot)
	}
	if !rep.Stale {
		t.Error("подмена версии не помечена: пользователь примет вчерашние данные за сегодняшние")
	}
}

func TestClosedWithoutUsableSnapshots(t *testing.T) {
	reader := &readerStub{snapshots: []model.Snapshot{snap(143, 0)}}

	_, err := New(reader).Closed(context.Background(), access.Full(), period.CurrentMonth, now())
	if !errors.Is(err, snapshot.ErrNoSnapshot) {
		t.Fatalf("err = %v, want ErrNoSnapshot", err)
	}
}

func TestClosedRejectsUnknownPeriod(t *testing.T) {
	reader := &readerStub{snapshots: []model.Snapshot{snap(142, 70000)}}

	if _, err := New(reader).Closed(context.Background(), access.Full(), "last_century", now()); err == nil {
		t.Fatal("неизвестный период принят молча")
	}
}

// Политика доезжает и до запроса (подразделение), и до движка (граница строк).
func TestPnLAppliesPolicy(t *testing.T) {
	reader := &readerStub{
		snapshots: []model.Snapshot{snap(142, 70000)},
		facts:     []pnl.Fact{{Col: 0, Item: "доходы", Sum: num(t, "10.00")}},
	}

	cols, err := period.ParseColumns(period.Month, []string{"2026-08"}, period.DefaultMaxColumns)
	if err != nil {
		t.Fatal(err)
	}

	got, err := New(reader).PnL(context.Background(), access.Policy{LastLine: "1", Divisions: model.Divisions{IDs: []int32{7}}}, 0, cols, 0)
	if err != nil {
		t.Fatalf("PnL: %v", err)
	}

	if reader.gotSnapshot != 142 || !only(reader.gotDivisions, 7) {
		t.Errorf("запрос: срез %d, подразделения %+v", reader.gotSnapshot, reader.gotDivisions)
	}
	if len(reader.gotCols) != 1 || reader.gotCols[0].From.Format(time.DateOnly) != "2026-08-01" {
		t.Errorf("колонки: %+v", reader.gotCols)
	}

	if n := len(got.Report.Lines); n != 2 || got.Report.Lines[n-1].Code != "1" {
		t.Errorf("граница «1» не применена: %+v", got.Report.Lines)
	}
}

// Явно выбранная старая версия читается и помечается как не новейшая;
// несуществующая и пустая — ErrSnapshotNotFound.
func TestPnLExplicitSnapshot(t *testing.T) {
	reader := &readerStub{snapshots: []model.Snapshot{snap(143, 70000), snap(142, 0), snap(141, 69000)}}
	svc := New(reader)
	cols := period.DefaultColumns(now(), period.DefaultMonths)

	got, err := svc.PnL(context.Background(), access.Policy{Divisions: model.Divisions{All: true}}, 141, cols, 0)
	if err != nil {
		t.Fatalf("PnL: %v", err)
	}
	if got.Snapshot.ID != 141 || !got.Stale {
		t.Errorf("срез %d stale=%v, ждали 141 и stale", got.Snapshot.ID, got.Stale)
	}

	for _, id := range []int64{142, 999} {
		if _, err = svc.PnL(context.Background(), access.Policy{Divisions: model.Divisions{All: true}}, id, cols, 0); !errors.Is(err, ErrSnapshotNotFound) {
			t.Errorf("срез %d: %v, ждали ErrSnapshotNotFound", id, err)
		}
	}
}

// Ограничения колонок: заданные берутся как есть; нет строки или пустые поля —
// значения из кода; месяцев по умолчанию не больше потолка.
func TestPnlLimits(t *testing.T) {
	cases := map[string]struct {
		cfg     model.PnlSettings
		missing bool
		want    period.Limits
	}{
		"нет строки":     {missing: true, want: period.Limits{MaxColumns: 12, DefaultMonths: 6}},
		"пустые поля":    {cfg: model.PnlSettings{}, want: period.Limits{MaxColumns: 12, DefaultMonths: 6}},
		"минус":          {cfg: model.PnlSettings{DefaultMonths: -3, MaxColumns: -1}, want: period.Limits{MaxColumns: 12, DefaultMonths: 6}},
		"заданные":       {cfg: model.PnlSettings{DefaultMonths: 3, MaxColumns: 24}, want: period.Limits{MaxColumns: 24, DefaultMonths: 3}},
		"месяцев > пот.": {cfg: model.PnlSettings{DefaultMonths: 9, MaxColumns: 4}, want: period.Limits{MaxColumns: 4, DefaultMonths: 4}},
	}

	for name, c := range cases {
		reader := &readerStub{pnlCfg: c.cfg, pnlMissing: c.missing}

		got, err := New(reader).PnlLimits(context.Background())
		if err != nil || got != c.want {
			t.Errorf("%s: %+v, %v; ждали %+v", name, got, err, c.want)
		}
	}
}

// Без отборов — текущий месяц; следующая страница держится среза и периода
// первой, а граница доступа берётся из политики заново.
func TestTransactionsCursorKeepsSnapshotAndPeriod(t *testing.T) {
	month := time.Date(2026, time.September, 1, 0, 0, 0, 0, time.UTC)
	reader := &readerStub{
		snapshots: []model.Snapshot{snap(1, 10)},
		txs:       []model.Transaction{{Key: model.TransactionKey{Period: month, ID: 5}}, {Key: model.TransactionKey{Period: month, ID: 6}}},
	}
	svc, ctx := New(reader), context.Background()

	first, err := svc.Transactions(ctx, access.Policy{Divisions: model.Divisions{All: true}, ShowUnmapped: true}, TransactionQuery{Limit: 1}, now())
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Rows) != 1 || first.NextCursor == "" || !first.From.Equal(month) || !first.To.Equal(month.AddDate(0, 1, 0)) {
		t.Fatalf("первая страница: %+v", first)
	}
	if !reader.gotScope.NoItem || len(reader.gotScope.ItemIDs) != 2 {
		t.Errorf("граница администратора: %+v", reader.gotScope)
	}

	reader.snapshots = append([]model.Snapshot{snap(2, 10)}, reader.snapshots...)

	next, err := svc.Transactions(ctx, access.Policy{LastLine: "1", Divisions: model.Divisions{IDs: []int32{7}}},
		TransactionQuery{Limit: 5, Cursor: first.NextCursor}, now().AddDate(0, 1, 0))
	if err != nil {
		t.Fatal(err)
	}
	if reader.gotSnapshot != 1 || !reader.gotFilter.From.Equal(month) || reader.gotAfter == nil || reader.gotAfter.ID != 5 {
		t.Errorf("вторая страница: срез %d, отбор %+v, после %+v", reader.gotSnapshot, reader.gotFilter, reader.gotAfter)
	}
	if !next.Stale || next.NextCursor != "" {
		t.Errorf("вторая страница: %+v", next)
	}
	if reader.gotScope.NoItem || !only(reader.gotScope.Divisions, 7) || len(reader.gotScope.ItemIDs) != 1 {
		t.Errorf("граница руководителя: %+v", reader.gotScope)
	}
}

// Сводка бота режется той же границей, что и отчёт сайта, и говорит об этом.
func TestClosedAppliesPolicy(t *testing.T) {
	reader := &readerStub{snapshots: []model.Snapshot{snap(1, 10)}}
	svc, ctx := New(reader), context.Background()

	rep, err := svc.Closed(ctx, access.Policy{LastLine: "1", Divisions: model.Divisions{IDs: []int32{7}}}, period.PreviousMonth, now())
	if err != nil {
		t.Fatal(err)
	}
	if g := reader.gotScope; !only(g.Divisions, 7) || g.NoItem || len(g.ItemIDs) != 1 || g.ItemIDs[0] != 10 || !rep.Limited {
		t.Errorf("руководитель: граница %+v, limited=%v", g, rep.Limited)
	}

	if rep, err = svc.Closed(ctx, access.Full(), period.PreviousMonth, now()); err != nil {
		t.Fatal(err)
	}
	if g := reader.gotScope; !g.Divisions.All || !g.NoItem || len(g.ItemIDs) != 2 || rep.Limited {
		t.Errorf("полный доступ: граница %+v, limited=%v", g, rep.Limited)
	}
}

// Ряды — этот год и те же месяцы прошлого, по всей компании; итоги — без
// текущего месяца, он не закончен.
func TestDashboard(t *testing.T) {
	line := func(v int32) *int32 { return &v }
	structure := pnl.Structure{
		Lines: []pnl.Line{
			{ID: 1, Code: "1.1", Kind: pnl.Section, Sort: 10},
			{ID: 2, Code: "1.2", Kind: pnl.Section, Sort: 20},
			{ID: 3, Code: "2", Kind: pnl.Section, Sort: 30},
			{ID: 4, Code: "4", Kind: pnl.Total, Sort: 40},
			{ID: 5, Code: "5.1", Kind: pnl.Section, Sort: 50},
			{ID: 6, Code: "6", Kind: pnl.Total, Sort: 60},
		},
		Items: map[string]*int32{"доходы": line(1), "возврат доходов": line(2), "админ. расходы": line(3), "прочие расходы": line(5)},
	}
	fact := func(col int, item, sum string) pnl.Fact { return pnl.Fact{Col: col, Item: item, Sum: num(t, sum)} }

	// Март: колонки 0–11 — 2024 (не загружен), 12–23 — 2025, 24–26 — 2026.
	reader := &readerStub{snapshots: []model.Snapshot{snap(2, 0), snap(1, 10)}, structure: &structure, facts: []pnl.Fact{
		fact(24, "доходы", "1000"), fact(24, "возврат доходов", "-100"), fact(24, "админ. расходы", "-300"), fact(24, "прочие расходы", "-50.50"),
		fact(25, "доходы", "500"),
		fact(26, "доходы", "70"),
		fact(12, "доходы", "10"),
		fact(14, "доходы", "9000"), fact(14, "админ. расходы", "-1"),
		fact(23, "доходы", "77"),
	}}
	svc, ctx := New(reader), context.Background()

	d, err := svc.Dashboard(ctx, 0, time.Date(2026, time.March, 31, 23, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}

	day := func(y int, m time.Month) time.Time { return time.Date(y, m, 1, 0, 0, 0, 0, time.UTC) }
	if len(reader.gotCols) != 27 || !reader.gotDivisions.All ||
		!reader.gotCols[0].From.Equal(day(2024, 1)) || !reader.gotCols[11].To.Equal(day(2025, 1)) ||
		!reader.gotCols[12].From.Equal(day(2025, 1)) || !reader.gotCols[26].To.Equal(day(2026, 4)) {
		t.Errorf("колонки: %+v", reader.gotCols)
	}
	years := []DashboardYear{{Year: 2024}, {Year: 2025, HasData: true}, {Year: 2026, HasData: true}}
	if !slices.Equal(d.Years, years) || d.Started != 3 || d.TotalMonths != 2 || !d.Stale || d.Incomplete || reader.gotSnapshot != 1 {
		t.Errorf("дашборд: %+v", d)
	}

	// Прошлые годы — все 12 месяцев, но в итоги и у них идут только два закрытых.
	empty, rest := strings.Repeat("0.00 ", 11), " "+strings.Repeat("0.00 ", 8)
	want := map[string]string{
		"revenue":          empty + "0.00 = 0.00 | 10.00 0.00 9000.00" + rest + "77.00 = 10.00 | 900.00 500.00 70.00 = 1400.00",
		"operating_profit": empty + "0.00 = 0.00 | 10.00 0.00 8999.00" + rest + "77.00 = 10.00 | 600.00 500.00 70.00 = 1100.00",
		"net_profit":       empty + "0.00 = 0.00 | 10.00 0.00 8999.00" + rest + "77.00 = 10.00 | 549.50 500.00 70.00 = 1049.50",
	}
	join := func(vs []pgtype.Numeric) string {
		out := make([]string, len(vs))
		for i, v := range vs {
			out[i] = money.Decimal(v)
		}

		return strings.Join(out, " ")
	}
	if len(d.Series) != len(want) {
		t.Fatalf("рядов %d", len(d.Series))
	}
	for _, s := range d.Series {
		parts := make([]string, len(s.Years))
		for i, y := range s.Years {
			parts[i] = join(y.Values) + " = " + money.Decimal(y.Total)
		}
		if got := strings.Join(parts, " | "); got != want[s.Code] {
			t.Errorf("%s: %s, ждали %s", s.Code, got, want[s.Code])
		}
	}

	// 20 марта февраль ещё закрывают: в итоги идёт один январь.
	d, err = svc.Dashboard(ctx, 0, time.Date(2026, time.March, 20, 23, 0, 0, 0, time.UTC))
	if err != nil || d.TotalMonths != 1 || d.ClosingDays != 20 || money.Decimal(d.Series[0].Years[2].Total) != "900.00" {
		t.Errorf("20 марта: %+v %v", d, err)
	}

	// Срок из настройки; 0 — месяц закрыт сразу, минус — значение из кода.
	for days, want := range map[int]int{0: 2, 40: 0, -1: 1} {
		reader.periodCfg.ClosingDays = &days
		if d, err = svc.Dashboard(ctx, 0, day(2026, 3)); err != nil || d.TotalMonths != want {
			t.Errorf("срок %d: закрыто %d, ждали %d (%v)", days, d.TotalMonths, want, err)
		}
	}
	reader.periodCfg.ClosingDays = nil

	// До 21 января закрывают декабрь — показан весь прошлый год; дальше новый, но
	// без итогов, пока 21 февраля не закроется январь.
	reader.facts = nil
	for _, c := range []struct {
		now                   time.Time
		year, started, closed int
	}{
		{day(2026, 1), 2025, 12, 11},
		{time.Date(2026, time.January, 20, 23, 0, 0, 0, time.UTC), 2025, 12, 11},
		{time.Date(2026, time.January, 21, 0, 0, 0, 0, time.UTC), 2026, 1, 0},
		{time.Date(2026, time.February, 20, 23, 0, 0, 0, time.UTC), 2026, 2, 0},
		{time.Date(2026, time.February, 21, 0, 0, 0, 0, time.UTC), 2026, 2, 1},
	} {
		if d, err = svc.Dashboard(ctx, 0, c.now); err != nil || d.Years[2].Year != c.year || d.Started != c.started || d.TotalMonths != c.closed {
			t.Errorf("%s: %+v %v, ждали %d год, месяцев %d, закрыто %d", c.now, d, err, c.year, c.started, c.closed)
		}
		// Последняя колонка — всегда текущий месяц, даже если на дашборде прошлый год.
		if last := reader.gotCols[len(reader.gotCols)-1]; !last.From.Equal(day(2026, c.now.Month())) || !d.Revenue[11].Month.From.Equal(last.From) {
			t.Errorf("%s: последняя колонка с %s, месяц диаграммы %s", c.now, last.From, d.Revenue[11].Month.Key)
		}
		if n := len(d.Series[0].Years[2].Values); n != c.started {
			t.Errorf("%s: месяцев в ряду %d, ждали %d", c.now, n, c.started)
		}
	}

	// Строка пропала из структуры — ошибка, а не нулевой ряд.
	structure.Lines = structure.Lines[:5]
	if _, err = svc.Dashboard(ctx, 0, day(2026, 3)); err == nil {
		t.Error("пропавшая строка 6 не замечена")
	}
}

// Выручка месяца: доходы минус возвраты по каждому подразделению, прочие статьи и
// месяцы не в счёт. Раскрытие строк в структуре на диаграмму не влияет.
func TestDashboardMonthRevenue(t *testing.T) {
	line := func(v int32) *int32 { return &v }
	structure := pnl.Structure{
		Lines: []pnl.Line{
			{ID: 1, Code: "1.1", Kind: pnl.Section, Sort: 10, Expand: []pnl.Dim{pnl.BySubItem}},
			{ID: 2, Code: "1.2", Kind: pnl.Section, Sort: 20},
			{ID: 3, Code: "2", Kind: pnl.Section, Sort: 30, Expand: []pnl.Dim{pnl.ByDivision}},
			{ID: 4, Code: "4", Kind: pnl.Total, Sort: 40},
			{ID: 6, Code: "6", Kind: pnl.Total, Sort: 60},
		},
		Items: map[string]*int32{"доходы": line(1), "возврат доходов": line(2), "админ. расходы": line(3)},
	}
	school, vi, sales, closed := pnl.Ref{ID: 1, Name: "Школа"}, pnl.Ref{ID: 2, Name: "ВИ"}, pnl.Ref{ID: 3, Name: "отдел продаж"}, pnl.Ref{ID: 4, Name: "закрытый"}
	facts := func(col int) []pnl.Fact {
		fact := func(col int, d pnl.Ref, item, sum string) pnl.Fact {
			return pnl.Fact{Col: col, Division: d, Item: item, Sum: num(t, sum)}
		}

		return []pnl.Fact{
			fact(col, school, "доходы", "100"), fact(col, vi, "доходы", "900.50"), fact(col, vi, "возврат доходов", "-100.50"),
			fact(col, sales, "возврат доходов", "-30"), fact(col, pnl.Ref{}, "доходы", "5"),
			fact(col, closed, "доходы", "7"), fact(col, closed, "возврат доходов", "-7"),
			fact(col, school, "админ. расходы", "-1000"), fact(col-1, school, "доходы", "77777"),
		}
	}
	show := func(m MonthRevenue) string {
		parts := make([]string, len(m.Divisions))
		for i, v := range m.Divisions {
			parts[i] = v.Name + " " + money.Decimal(v.Sum)
		}

		return strings.Join(parts, "; ") + " = " + money.Decimal(m.Total)
	}
	want := "ВИ 800.00; Школа 100.00;  5.00; отдел продаж -30.00 = 875.00"

	reader := &readerStub{snapshots: []model.Snapshot{snap(1, 10)}, structure: &structure}
	svc := New(reader)

	// В марте месяц — последний в ряду, в начале января его в рядах нет вовсе.
	for _, c := range []struct {
		now time.Time
		col int
		key string

		first string
	}{
		{time.Date(2026, time.March, 5, 0, 0, 0, 0, time.UTC), 26, "2026-03", "2025-04"},
		{time.Date(2026, time.January, 5, 0, 0, 0, 0, time.UTC), 36, "2026-01", "2025-02"},
	} {
		reader.facts = facts(c.col)

		d, err := svc.Dashboard(context.Background(), 0, c.now)
		if err != nil {
			t.Fatal(err)
		}

		if len(d.Revenue) != 12 {
			t.Fatalf("месяцев %d", len(d.Revenue))
		}
		last := d.Revenue[11]
		if got := show(last); got != want || last.Month.Key != c.key || last.Closed {
			t.Errorf("%s (закрыт: %v): %q, ждали %q", last.Month.Key, last.Closed, got, want)
		}
		// Прошлый месяц — из соседней колонки; самый старый — на 11 месяцев раньше и закрыт.
		if got := show(d.Revenue[10]); got != "Школа 77777.00 = 77777.00" {
			t.Errorf("прошлый месяц %s: %q", d.Revenue[10].Month.Key, got)
		}
		if first := d.Revenue[0]; first.Month.Key != c.first || !first.Closed || show(first) != " = 0.00" {
			t.Errorf("первый месяц: %+v, ждали %s", first, c.first)
		}
	}

	// Срок закрытия больше месяца: в феврале ряды ещё за прошлый год, и добавлены
	// колонки и января, и февраля.
	days := 60
	reader.periodCfg.ClosingDays = &days
	reader.facts = facts(37)

	d, err := svc.Dashboard(context.Background(), 0, time.Date(2026, time.February, 5, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if d.Years[2].Year != 2025 || len(d.Series[0].Years[2].Values) != 12 ||
		show(d.Revenue[11]) != want || show(d.Revenue[10]) != "Школа 77777.00 = 77777.00" {
		t.Errorf("срок 60 дней: %+v", d)
	}

	if structure.Lines[0].Expand[0] != pnl.BySubItem {
		t.Error("структура отчёта испорчена раскрытием для диаграммы")
	}
}

// Выгрузка обходит все страницы одного среза и отдаёт ошибку чтения, а не молчит.
func TestExportWalksPages(t *testing.T) {
	month := time.Date(2026, time.September, 1, 0, 0, 0, 0, time.UTC)
	reader := &pagesStub{readerStub: readerStub{snapshots: []model.Snapshot{snap(1, 10)}}, total: 2*exportPage + 1}
	for i := range reader.total {
		reader.txs = append(reader.txs, model.Transaction{ID: int64(i + 1), Key: model.TransactionKey{Period: month, ID: int64(i + 1)}})
	}

	first, rows, err := New(reader).Export(context.Background(), access.Policy{Divisions: model.Divisions{All: true}, ShowUnmapped: true}, TransactionQuery{}, now())
	if err != nil || first.Total == nil {
		t.Fatalf("%+v %v", first, err)
	}

	n := int64(0)
	for tx, err := range rows {
		if n++; err != nil || tx.ID != n {
			t.Fatalf("строка %d: id %d, %v", n, tx.ID, err)
		}
	}
	if n != int64(reader.total) || reader.calls != 3 {
		t.Errorf("строк %d, чтений %d", n, reader.calls)
	}

	reader.failAfter = reader.calls + 1
	_, rows, err = New(reader).Export(context.Background(), access.Policy{Divisions: model.Divisions{All: true}, ShowUnmapped: true}, TransactionQuery{}, now())
	if err != nil {
		t.Fatal(err)
	}

	var last error
	for _, last = range rows {
	}
	if last == nil {
		t.Error("ошибка второй страницы потерялась")
	}
}

// pagesStub отдаёт проводки после ключа, как база.
type pagesStub struct {
	readerStub
	total, calls, failAfter int
}

func (r *pagesStub) Transactions(
	_ context.Context, _ int64, _ model.TransactionScope, _ model.TransactionFilter, after *model.TransactionKey, limit int,
) ([]model.Transaction, error) {
	if r.calls++; r.failAfter > 0 && r.calls > r.failAfter {
		return nil, errors.New("база упала")
	}

	from := 0
	if after != nil {
		from = int(after.ID)
	}

	return r.txs[from:min(from+limit, len(r.txs))], nil
}

// Отчёт подразделения: разделы раскрыты до подстатей, расходы сложены по
// подстатьям всех разделов, чужое подразделение руководителю — пустое.
func TestPnLByDivision(t *testing.T) {
	line := func(id int32, code string, kind pnl.Kind) pnl.Line {
		return pnl.Line{ID: id, Code: code, Title: code, Kind: kind, Sort: int(id)}
	}
	one, two, four := int32(1), int32(2), int32(4)
	reader := &readerStub{
		snapshots: []model.Snapshot{snap(142, 70000)},
		structure: &pnl.Structure{
			Lines: []pnl.Line{line(1, "1.1", pnl.Section), line(2, "1.3", pnl.Section), line(3, "1", pnl.Total), line(4, "2", pnl.Section), line(5, "4", pnl.Total)},
			Items: map[string]*int32{"доходы": &one, "произв. расходы": &two, "админ. расходы": &four},
		},
	}
	fact := func(col int, item string, sub int32, name, sum string) {
		reader.facts = append(reader.facts, pnl.Fact{Col: col, Item: item, SubItem: pnl.Ref{ID: sub, Name: name}, Sum: num(t, sum)})
	}
	fact(0, "доходы", 50, "курсы", "1000.00")
	// Раздел ниже валовой прибыли и возврат, который больше расхода месяца.
	fact(0, "произв. расходы", 1, "зарплата", "-100.10")
	fact(0, "админ. расходы", 1, "зарплата", "-200.20")
	fact(1, "произв. расходы", 1, "зарплата", "5.00")
	for i := range int32(7) {
		fact(1, "произв. расходы", 10+i, fmt.Sprintf("п%d", i), fmt.Sprintf("-%d.00", 10+i))
	}
	fact(1, "произв. расходы", 30, "ноль", "0.00")

	cols := period.DefaultColumns(now(), 2)

	got, err := New(reader).PnL(context.Background(), access.Policy{Divisions: model.Divisions{All: true}}, 0, cols, 5)
	if err != nil {
		t.Fatal(err)
	}
	if !only(reader.gotDivisions, 5) {
		t.Errorf("запрос по подразделениям %+v", reader.gotDivisions)
	}
	if c := got.Report.Lines[0].Children; len(c) != 1 || c[0].Dim != pnl.BySubItem || c[0].Name != "курсы" {
		t.Errorf("раскрытие выручки: %+v", c)
	}

	if lines := got.Report.Lines; len(lines) != 3 || lines[2].Code != "1" {
		t.Errorf("отчёт не обрезан на валовой прибыли: %+v", lines)
	}

	text := func(values []pgtype.Numeric) string {
		out := ""
		for _, v := range values {
			out += money.Decimal(v) + " "
		}

		return strings.TrimSpace(out)
	}
	e := got.Expenses
	if !slices.Equal(e.Lines, []string{"1.3"}) || text(e.Total) != "100.10 86.00" {
		t.Errorf("разделы %v, всего %s", e.Lines, text(e.Total))
	}
	if len(e.Largest) != 6 || e.Largest[0].Name != "зарплата" || text(e.Largest[0].Values) != "100.10 -5.00" || e.Largest[1].Name != "п6" {
		t.Errorf("крупнейшие: %+v", e.Largest)
	}
	// 10 + 11: нулевая подстатья в остальных не числится.
	if e.OthersCount != 2 || text(e.Others) != "0.00 21.00" {
		t.Errorf("остальные: %d на %s", e.OthersCount, text(e.Others))
	}

	other, err := New(reader).PnL(context.Background(), access.Policy{Divisions: model.Divisions{IDs: []int32{7}}}, 0, cols, 5)
	if err != nil || text(other.Report.Lines[0].Values) != "0.00 0.00" || other.Expenses.OthersCount+len(other.Expenses.Largest) != 0 {
		t.Errorf("чужое подразделение: %+v %v", other, err)
	}

	if all, err := New(reader).PnL(context.Background(), access.Policy{Divisions: model.Divisions{All: true}}, 0, cols, 0); err != nil || all.Expenses != nil {
		t.Errorf("расходы без подразделения: %+v %v", all.Expenses, err)
	}
}

// only — граница ровно из одного подразделения id.
func only(d model.Divisions, id int32) bool {
	return !d.All && slices.Equal(d.IDs, []int32{id})
}
