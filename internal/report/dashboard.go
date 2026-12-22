package report

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"investudy_bot/internal/lib/money"
	"investudy_bot/internal/lib/period"
	"investudy_bot/internal/model"
	"investudy_bot/internal/pnl"
)

// Series — показатель дашборда. Ряд — сумма строк ОПиУ с кодами lines.
type Series struct {
	Code, Title string
	// Years — в порядке Dashboard.Years.
	Years []YearValues

	lines []string
}

// YearValues — показатель за один год.
type YearValues struct {
	// Values — суммы по месяцам.
	Values []pgtype.Numeric
	// Total — итог с начала года за закрытые месяцы.
	Total pgtype.Numeric
}

// DashboardYear — год дашборда.
type DashboardYear struct {
	Year int
	// HasData — за его месяцы есть проводки. Год раньше MIN_PERIOD не загружен,
	// и без признака его нули выглядели бы настоящими.
	HasData bool
}

// dashboardYears — сколько последних лет отдаётся; какие показать, выбирают на сайте.
const dashboardYears = 3

// dashboardSeries — ряды дашборда (решение 13 плана).
func dashboardSeries() []Series {
	return []Series{
		{Code: "revenue", Title: "Выручка", lines: []string{"1.1", "1.2"}},
		{Code: "operating_profit", Title: "Операционная прибыль", lines: []string{"4"}},
		{Code: "net_profit", Title: "Чистая прибыль", lines: []string{"6"}},
	}
}

// Dashboard — ряды по компании с января по текущий месяц, а пока январь не
// закрыт — за весь прошлый год.
type Dashboard struct {
	Snapshot model.Snapshot
	Stale    bool
	// Years — от старого к новому, последний — показываемый: текущий или, пока
	// январь не закрыт, прошлый.
	Years []DashboardYear
	// Months — сколько месяцев в рядах.
	Months int
	// TotalMonths — сколько первых месяцев закрыто и вошло в итоги. У остальных
	// в последнем из Years проводки ещё вносят.
	TotalMonths int
	// ClosingDays — срок закрытия, по которому это решено.
	ClosingDays int
	Series      []Series
	// Incomplete — в этих месяцах есть неразмеченные статьи.
	Incomplete bool
}

// Dashboard считает ряды дашборда.
//
// Политики в параметрах нет намеренно: дашборд — единственное исключение из
// границы доступа, ряды по компании видят все роли (docs/access.md). Поэтому
// наружу уходят только эти ряды: ни статей, ни подразделений.
func (s *Service) Dashboard(ctx context.Context, snapshotID int64, now time.Time) (Dashboard, error) {
	current, stale, err := s.resolve(ctx, snapshotID)
	if err != nil {
		return Dashboard{}, err
	}

	structure, err := s.reader.PnlStructure(ctx)
	if err != nil {
		return Dashboard{}, err
	}

	closingDays, err := s.ClosingDays(ctx)
	if err != nil {
		return Dashboard{}, err
	}

	year, months := now.Year(), int(now.Month())
	// До закрытия января в новом году показать нечего: ни итогов, ни сравнения,
	// а декабрь, который ещё закрывают, пропал бы с дашборда.
	if !period.YearMonths(year, 1)[0].Closed(now, closingDays) {
		year, months = year-1, 12
	}

	// Прошлые годы на это не влияют: те же месяцы у них давно закрыты.
	closed := 0
	for _, m := range period.YearMonths(year, months) {
		if m.Closed(now, closingDays) {
			closed++
		}
	}

	years := make([]DashboardYear, dashboardYears)
	// Все годы — одним запросом: месяцы первого, за ними второго и так далее.
	ranges := make([]period.Range, 0, dashboardYears*months)
	for i := range years {
		years[i].Year = year - dashboardYears + 1 + i
		ranges = append(ranges, period.YearMonths(years[i].Year, months)...)
	}

	facts, err := s.reader.PnlFacts(ctx, current.ID, ranges, 0)
	if err != nil {
		return Dashboard{}, err
	}

	for _, f := range facts {
		years[f.Col/months].HasData = true
	}

	// Тем же движком, что и отчёт: цифры дашборда и ОПиУ обязаны сходиться.
	rep, err := pnl.Build(structure, len(ranges), facts, "")
	if err != nil {
		return Dashboard{}, err
	}

	lines := make(map[string][]pgtype.Numeric, len(rep.Lines))
	for _, l := range rep.Lines {
		lines[l.Code] = l.Values
	}

	out := Dashboard{
		Snapshot: current, Stale: stale, Years: years, Months: months, TotalMonths: closed, ClosingDays: closingDays,
		Series: dashboardSeries(), Incomplete: len(rep.Unmapped) > 0,
	}

	for i := range out.Series {
		sr := &out.Series[i]
		values := make([]pgtype.Numeric, len(ranges))

		for col := range values {
			parts := make([]pgtype.Numeric, len(sr.lines))
			for j, code := range sr.lines {
				line, ok := lines[code]
				if !ok {
					// Ноль вместо пропавшей строки выглядел бы настоящей цифрой.
					return Dashboard{}, fmt.Errorf("дашборд: строки %q нет в структуре ОПиУ", code)
				}

				parts[j] = line[col]
			}

			values[col] = money.Sum(parts)
		}

		sr.Years = make([]YearValues, len(years))
		for y := range sr.Years {
			v := values[y*months : (y+1)*months]
			// Незакрытые месяцы не в счёт: с ними этот год проигрывал бы прошлым,
			// у которых те же месяцы полные.
			sr.Years[y] = YearValues{Values: v, Total: money.Sum(v[:out.TotalMonths])}
		}
	}

	return out, nil
}
