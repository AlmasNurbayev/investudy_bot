// Package export собирает файлы с проводками: Excel и PDF.
package export

import (
	"slices"

	"github.com/guregu/null/v6"

	"investudy_bot/internal/model"
)

type kind int

const (
	text kind = iota
	day
	amount
	rate
)

// Column — колонка файла. Набор, порядок и названия — те же, что в таблице на
// сайте (web/src/pages/transactions/columns.ts), их сверяет TestColumnsMatchSite.
type Column struct {
	ID, Title string

	kind kind
	// text — значение текстом; у сумм и курса — десятичная строка из базы.
	text func(model.Transaction) string
	day  func(model.Transaction) null.Time
	// width — ширина в PDF, мм: меньше содержимое рвётся посреди слова.
	width float64
	// grow — доля свободного места листа, которую колонка забирает себе.
	grow float64
}

func columns() []Column {
	str := func(id, title string, width, grow float64, f func(model.Transaction) null.String) Column {
		return Column{ID: id, Title: title, width: width, grow: grow, text: func(t model.Transaction) string { return f(t).String }}
	}
	ref := func(id, title string, width, grow float64, f func(model.Transaction) model.Ref) Column {
		return Column{ID: id, Title: title, width: width, grow: grow, text: func(t model.Transaction) string { return f(t).Name }}
	}
	money := func(id, title string, f func(model.Transaction) null.String) Column {
		c := str(id, title, 25, 0, f)
		c.kind = amount

		return c
	}
	date := func(id, title string, f func(model.Transaction) null.Time) Column {
		return Column{ID: id, Title: title, kind: day, day: f, width: 17}
	}

	exRate := str("ex_rate", "Курс", 18, 0, func(t model.Transaction) null.String { return t.ExRate })
	exRate.kind = rate

	return []Column{
		date("date", "Дата", func(t model.Transaction) null.Time { return t.Date }),
		date("period", "Период", func(t model.Transaction) null.Time { return t.Period }),
		money("sum_dash", "Сумма", func(t model.Transaction) null.String { return t.SumDash }),
		ref("division", "Подразделение", 25, 1, func(t model.Transaction) model.Ref { return t.Division }),
		ref("item", "Статья", 20, 1, func(t model.Transaction) model.Ref { return t.Item }),
		ref("sub_item", "Подстатья", 24, 1, func(t model.Transaction) model.Ref { return t.SubItem }),
		str("sender", "Контрагент", 32, 2, func(t model.Transaction) null.String { return t.Sender }),
		str("description", "Назначение платежа", 44, 4, func(t model.Transaction) null.String { return t.Description }),
		str("comment2", "Комментарий", 24, 1, func(t model.Transaction) null.String { return t.Comment2 }),
		str("bank", "Банк", 14, 0, func(t model.Transaction) null.String { return t.Bank }),
		str("organization", "Организация", 22, 0, func(t model.Transaction) null.String { return t.Organization }),
		str("num_oper", "Номер операции", 20, 1, func(t model.Transaction) null.String { return t.NumOper }),
		str("type_oper", "Тип операции", 18, 1, func(t model.Transaction) null.String { return t.TypeOper }),
		ref("fin_type", "Доход или расход", 22, 0, func(t model.Transaction) model.Ref { return t.FinType }),
		ref("vid", "Вид", 24, 1, func(t model.Transaction) model.Ref { return t.Vid }),
		money("debet", "Дебет", func(t model.Transaction) null.String { return t.Debet }),
		money("credit", "Кредит", func(t model.Transaction) null.String { return t.Credit }),
		money("debet_val", "Дебет, валюта", func(t model.Transaction) null.String { return t.DebetVal }),
		money("credit_val", "Кредит, валюта", func(t model.Transaction) null.String { return t.CreditVal }),
		exRate,
		money("sum_revenue", "Сумма дохода", func(t model.Transaction) null.String { return t.SumRevenue }),
		money("sum_cost", "Сумма расхода", func(t model.Transaction) null.String { return t.SumCost }),
		money("sum_return", "Сумма возврата", func(t model.Transaction) null.String { return t.SumReturn }),
		str("comment1", "Учёт", 24, 1, func(t model.Transaction) null.String { return t.Comment1 }),
	}
}

// Columns — колонки с указанными id, всегда в одном порядке; без id — все.
func Columns(ids []string) []Column {
	all := columns()
	if len(ids) == 0 {
		return all
	}

	return slices.DeleteFunc(all, func(c Column) bool { return !slices.Contains(ids, c.ID) })
}
