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
	// Values — суммы по месяцам: все 12, у последнего года — только начавшиеся.
	// Ноль за будущий месяц выглядел бы настоящей суммой.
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

const monthsInYear = 12

// dashboardSeries — ряды дашборда (решение 13 плана).
func dashboardSeries() []Series {
	return []Series{
		{Code: "revenue", Title: "Выручка", lines: []string{"1.1", "1.2"}},
		{Code: "operating_profit", Title: "Операционная прибыль", lines: []string{"4"}},
		{Code: "net_profit", Title: "Чистая прибыль", lines: []string{"6"}},
	}
}

// DashboardLines — номера строк ОПиУ, из которых сложен дашборд: без любой из них он
// не считается, поэтому правка структуры их не удаляет.
func DashboardLines() []string {
	var out []string
	for _, s := range dashboardSeries() {
		out = append(out, s.lines...)
	}

	return out
}

// Dashboard — ряды по компании: прошлые годы целиком, текущий — по текущий месяц.
type Dashboard struct {
	Snapshot model.Snapshot
	Stale    bool
	// Years — от старого к новому, последний — показываемый: текущий или, пока
	// не закрыт прошлый декабрь, прошлый.
	Years []DashboardYear
	// Started — сколько месяцев последнего года началось.
	Started int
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

	year, started := now.Year(), int(now.Month())
	// Пока декабрь закрывают, он нужен на дашборде вместе со своим годом. Дальше —
	// новый год, хотя итогов в нём ещё нет: видна должна быть текущая выручка.
	if !period.YearMonths(year-1, monthsInYear)[monthsInYear-1].Closed(now, closingDays) {
		year, started = year-1, monthsInYear
	}

	// Прошлые годы на это не влияют: те же месяцы у них давно закрыты.
	closed := 0
	for _, m := range period.YearMonths(year, started) {
		if m.Closed(now, closingDays) {
			closed++
		}
	}

	years := make([]DashboardYear, dashboardYears)
	// Все годы — одним запросом: 12 месяцев первого, за ними второго, а у
	// последнего — только начавшиеся.
	ranges := make([]period.Range, 0, dashboardYears*monthsInYear)
	for i := range years {
		years[i].Year = year - dashboardYears + 1 + i

		months := monthsInYear
		if years[i].Year == year {
			months = started
		}

		ranges = append(ranges, period.YearMonths(years[i].Year, months)...)
	}

	facts, err := s.reader.PnlFacts(ctx, current.ID, ranges, 0)
	if err != nil {
		return Dashboard{}, err
	}

	for _, f := range facts {
		years[f.Col/monthsInYear].HasData = true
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
		Snapshot: current, Stale: stale, Years: years, Started: started, TotalMonths: closed, ClosingDays: closingDays,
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
			v := values[y*monthsInYear : min((y+1)*monthsInYear, len(values))]
			// Незакрытые месяцы не в счёт: с ними этот год проигрывал бы прошлым,
			// у которых те же месяцы полные.
			sr.Years[y] = YearValues{Values: v, Total: money.Sum(v[:out.TotalMonths])}
		}
	}

	return out, nil
}
