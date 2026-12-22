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
	// Current, Previous — суммы по месяцам этого и прошлого года.
	Current, Previous []pgtype.Numeric
	// CurrentTotal, PreviousTotal — итоги с начала года за законченные месяцы.
	CurrentTotal, PreviousTotal pgtype.Numeric

	lines []string
}

// dashboardSeries — ряды дашборда (решение 13 плана).
func dashboardSeries() []Series {
	return []Series{
		{Code: "revenue", Title: "Выручка", lines: []string{"1.1", "1.2"}},
		{Code: "operating_profit", Title: "Операционная прибыль", lines: []string{"4"}},
		{Code: "net_profit", Title: "Чистая прибыль", lines: []string{"6"}},
	}
}

// Dashboard — ряды по компании с января по текущий месяц.
type Dashboard struct {
	Snapshot model.Snapshot
	Stale    bool
	Year     int
	// Months — сколько месяцев в рядах; последний — текущий, неполный.
	Months int
	// TotalMonths — сколько из них вошло в итоги: все, кроме текущего.
	TotalMonths int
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

	year, months := now.Year(), int(now.Month())

	// Оба года — одним запросом: сначала месяцы этого, за ними прошлого.
	ranges := append(period.YearMonths(year, months), period.YearMonths(year-1, months)...)

	facts, err := s.reader.PnlFacts(ctx, current.ID, ranges, 0)
	if err != nil {
		return Dashboard{}, err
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
		Snapshot: current, Stale: stale, Year: year, Months: months, TotalMonths: months - 1,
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

		sr.Current, sr.Previous = values[:months], values[months:]
		// Текущий месяц не закончен: с ним этот год проигрывал бы прошлому,
		// у которого тот же месяц полный.
		sr.CurrentTotal = money.Sum(sr.Current[:out.TotalMonths])
		sr.PreviousTotal = money.Sum(sr.Previous[:out.TotalMonths])
	}

	return out, nil
}
