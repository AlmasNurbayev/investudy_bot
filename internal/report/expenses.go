package report

import (
	"cmp"
	"slices"

	"github.com/jackc/pgx/v5/pgtype"

	"investudy_bot/internal/lib/money"
	"investudy_bot/internal/pnl"
)

// largestExpenses — сколько подстатей диаграмма показывает отдельно: больше
// цветов рядом не различить, остальные идут одной суммой.
const largestExpenses = 6

// divisionLastLine — последняя строка отчёта подразделения, включительно: валовая
// прибыль. Всё, что ниже, — расходы и доходы компании, а не подразделения (решено
// 23.12.2026).
const divisionLastLine = "1"

// ExpenseLines — номера разделов с расходами в отчёте подразделения.
//
// Раздел, пропавший из структуры, молча выпал бы из диаграммы, поэтому правка
// структуры эти строки не удаляет.
func ExpenseLines() []string { return []string{"1.3"} }

// divisionLines обрезает отчёт на валовой прибыли. Уже посчитанный, а не границей
// в расчёте: так обрезка не может показать роли больше, чем ей положено.
func divisionLines(lines []pnl.LineValues) []pnl.LineValues {
	if i := slices.IndexFunc(lines, func(l pnl.LineValues) bool { return l.Code == divisionLastLine }); i >= 0 {
		return lines[:i+1]
	}

	return lines
}

// Expenses — расходы подразделения по подстатьям. Знак обратный отчёту: расход —
// плюс, минус — вернули больше, чем потратили.
type Expenses struct {
	// Lines — номера вошедших разделов.
	Lines []string
	Total []pgtype.Numeric
	// Largest — крупнейшие подстатьи за все колонки, от большей к меньшей.
	Largest []Expense
	// Others — сумма остальных, OthersCount — сколько их.
	Others      []pgtype.Numeric
	OthersCount int
}

// Expense — подстатья с суммами по колонкам. Ref с ID = 0 — подстатья не заполнена.
type Expense struct {
	pnl.Ref
	Values []pgtype.Numeric
}

// expand заменяет раскрытие строк, выбранных pick. Раскрытие из структуры правят
// в админке под отчёт, и другим страницам оно не указ.
func expand(s pnl.Structure, dim pnl.Dim, pick func(pnl.Line) bool) pnl.Structure {
	s.Lines = slices.Clone(s.Lines)
	for i, l := range s.Lines {
		if pick(l) {
			s.Lines[i].Expand = []pnl.Dim{dim}
		}
	}

	return s
}

// expenses складывает расходы отчёта по подстатьям: одна и та же подстатья бывает
// в нескольких разделах. Строки отчёта должны быть раскрыты по подстатьям.
func expenses(rep pnl.Report, cols int) Expenses {
	out := Expenses{Total: zeros(cols), Others: zeros(cols)}

	bySubItem := map[pnl.Ref][]pgtype.Numeric{}
	for _, l := range rep.Lines {
		if !slices.Contains(ExpenseLines(), l.Code) {
			continue
		}

		out.Lines = append(out.Lines, l.Code)
		subtract(out.Total, l.Values)
		for _, n := range l.Children {
			if bySubItem[n.Ref] == nil {
				bySubItem[n.Ref] = zeros(cols)
			}
			subtract(bySubItem[n.Ref], n.Values)
		}
	}

	var list []Expense
	for ref, values := range bySubItem {
		if slices.ContainsFunc(values, func(v pgtype.Numeric) bool { return money.Cmp(v, pgtype.Numeric{}) != 0 }) {
			list = append(list, Expense{Ref: ref, Values: values})
		}
	}
	slices.SortFunc(list, func(a, b Expense) int {
		return cmp.Or(money.Cmp(money.Sum(b.Values), money.Sum(a.Values)), cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
	})

	n := min(len(list), largestExpenses)
	out.Largest, out.OthersCount = list[:n], len(list)-n
	for _, e := range list[n:] {
		for i, v := range e.Values {
			out.Others[i] = money.Add(out.Others[i], v)
		}
	}

	return out
}

func subtract(from, values []pgtype.Numeric) {
	for i, v := range values {
		from[i] = money.Add(from[i], money.Neg(v))
	}
}

// zeros — нулевые суммы, а не NULL: пустая сумма ушла бы в ответ пустой строкой.
func zeros(n int) []pgtype.Numeric {
	out := make([]pgtype.Numeric, n)
	for i := range out {
		out[i] = money.Sum(nil)
	}

	return out
}
