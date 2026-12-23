package repository_test

import (
	"context"
	"slices"
	"testing"

	"github.com/guregu/null/v6"

	"investudy_bot/internal/model"
)

// Каждая колонка листа доезжает в своё поле, пустые остаются пустыми, курс
// не теряет знаков. Проводка без статьи видна только с NoItem, без периода —
// только с Gaps.
func TestTransactionsFields(t *testing.T) {
	reader, store, _ := newReader(t)
	ctx := context.Background()

	full := model.Row{
		Date: date(t, "15.03.2026"), Period: date(t, "01.03.2026"),
		NumOper: null.StringFrom("n"), TypeOper: null.StringFrom("4"),
		DebetVal: null.FloatFrom(1.1), CreditVal: null.FloatFrom(2.2), ExRate: null.FloatFrom(512.12345678),
		Debet: null.FloatFrom(3.3), Credit: null.FloatFrom(4.4),
		Sender: null.StringFrom("sender"), Description: null.StringFrom("descr"),
		Bank: null.StringFrom("bank"), Organization: null.StringFrom("org"),
		Division: "ВИ", Item: "доходы", SubItem: "курсы", FinType: "доход", Vid: "производство",
		Comment1: null.StringFrom("c1"), Comment2: null.StringFrom("c2"),
		SumDash: null.FloatFrom(-5), SumRevenue: null.FloatFrom(6), SumCost: null.FloatFrom(7), SumReturn: null.FloatFrom(8),
	}

	tx, err := store.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	id, err := tx.BeginSnapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.InsertRows(ctx, id, []model.Row{
		full, {Period: date(t, "01.03.2026")}, {Item: "доходы"},
	}); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	items, err := reader.Items(ctx)
	if err != nil || len(items) != 1 {
		t.Fatalf("items: %v %v", items, err)
	}

	from, to := march(t)
	scope := model.TransactionScope{ItemIDs: []int32{items[0].ID}, Divisions: model.Divisions{All: true}}
	filter := model.TransactionFilter{From: from, To: to}

	rows, err := reader.Transactions(ctx, id, scope, filter, nil, 10)
	if err != nil || len(rows) != 1 {
		t.Fatalf("строк %d, ждали 1: %v", len(rows), err)
	}

	r := rows[0]
	if !r.Date.Time.Equal(full.Date.Time) || !r.Period.Time.Equal(from) {
		t.Errorf("даты: %s, %s", r.Date.Time, r.Period.Time)
	}
	for name, v := range map[string][2]string{
		"num_oper": {r.NumOper.String, "n"}, "type_oper": {r.TypeOper.String, "4"},
		"debet_val": {r.DebetVal.String, "1.10"}, "credit_val": {r.CreditVal.String, "2.20"},
		"ex_rate": {r.ExRate.String, "512.12345678"},
		"debet":   {r.Debet.String, "3.30"}, "credit": {r.Credit.String, "4.40"},
		"sender": {r.Sender.String, "sender"}, "description": {r.Description.String, "descr"},
		"bank": {r.Bank.String, "bank"}, "organization": {r.Organization.String, "org"},
		"division": {r.Division.Name, "ВИ"}, "item": {r.Item.Name, "доходы"}, "sub_item": {r.SubItem.Name, "курсы"},
		"fin_type": {r.FinType.Name, "доход"}, "vid": {r.Vid.Name, "производство"},
		"comment1": {r.Comment1.String, "c1"}, "comment2": {r.Comment2.String, "c2"},
		"sum_dash": {r.SumDash.String, "-5.00"}, "sum_revenue": {r.SumRevenue.String, "6.00"},
		"sum_cost": {r.SumCost.String, "7.00"}, "sum_return": {r.SumReturn.String, "8.00"},
	} {
		if v[0] != v[1] {
			t.Errorf("%s = %q, ждали %q", name, v[0], v[1])
		}
	}

	// Пустая граница — ничего, а не всё.
	if rows, err = reader.Transactions(ctx, id, model.TransactionScope{Divisions: model.Divisions{All: true}}, filter, nil, 10); err != nil || len(rows) != 0 {
		t.Errorf("без видимых статей строк %d: %v", len(rows), err)
	}

	rows, err = reader.Transactions(ctx, id, model.TransactionScope{NoItem: true, Divisions: model.Divisions{All: true}}, filter, nil, 10)
	if err != nil || len(rows) != 1 {
		t.Fatalf("без статьи строк %d, ждали 1: %v", len(rows), err)
	}
	if e := rows[0]; e.Item.ID != 0 || e.Date.Valid || e.SumDash.Valid || e.Bank.Valid {
		t.Errorf("пустые ячейки заполнились: %+v", e)
	}

	// Та же граница у сводки бота.
	for name, c := range map[string]struct {
		scope model.TransactionScope
		rows  int
	}{
		"видна статья":        {scope, 1},
		"видна и без статьи":  {model.TransactionScope{ItemIDs: scope.ItemIDs, NoItem: true, Divisions: model.Divisions{All: true}}, 2},
		"чужое подразделение": {model.TransactionScope{ItemIDs: scope.ItemIDs, Divisions: model.Divisions{IDs: []int32{r.Division.ID + 1}}}, 0},
		"своё подразделение":  {model.TransactionScope{ItemIDs: scope.ItemIDs, Divisions: model.Divisions{IDs: []int32{r.Division.ID, r.Division.ID + 1}}}, 1},
		"граница забыта":      {model.TransactionScope{ItemIDs: scope.ItemIDs}, 0},
		"ни одной статьи":     {model.TransactionScope{Divisions: model.Divisions{All: true}}, 0},
	} {
		rep, err := reader.ClosedReport(ctx, id, c.scope, from, to, nil)
		if err != nil || len(rep) != c.rows {
			t.Errorf("сводка, %s: строк %d, ждали %d: %v", name, len(rep), c.rows, err)
		}
	}
}

// Gaps оставляет проводки без даты, периода или подразделения. Месяц без
// периода — по дате, без обеих — любой; по страницам ничего не теряется.
func TestTransactionsGaps(t *testing.T) {
	reader, store, conn := newReader(t)
	ctx := context.Background()

	tx, err := store.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	id, err := tx.BeginSnapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}

	mar, day := date(t, "01.03.2026"), date(t, "15.03.2026")
	in := func(name string, r model.Row) model.Row {
		r.Sender = null.StringFrom(name)
		return r
	}
	if _, err = tx.InsertRows(ctx, id, []model.Row{
		in("полная", model.Row{Date: day, Period: mar, Division: "ВИ"}),
		in("полная без суммы", model.Row{Date: day, Period: mar, Division: "ВИ", SumDash: null.FloatFrom(0)}),
		in("без даты", model.Row{Period: mar, Division: "ВИ", SumDash: null.FloatFrom(5)}),
		in("без периода", model.Row{Date: day, Division: "ВИ", SumDash: null.FloatFrom(7)}),
		in("без подразделения, сумма 0", model.Row{Date: day, Period: mar, SumDash: null.FloatFrom(0)}),
		in("без всего", model.Row{}),
		in("без периода, апрель", model.Row{Date: date(t, "02.04.2026"), Division: "ВИ"}),
		in("период апрель, дата март", model.Row{Date: day, Period: date(t, "01.04.2026")}),
	}); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	from, to := march(t)
	scope := model.TransactionScope{NoItem: true, Divisions: model.Divisions{All: true}}
	filter := model.TransactionFilter{From: from, To: to, Gaps: true}

	var got []string
	var after *model.TransactionKey
	for range 10 {
		rows, err := reader.Transactions(ctx, id, scope, filter, after, 1)
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) == 0 {
			break
		}
		got, after = append(got, rows[0].Sender.String), &rows[0].Key
	}

	want := []string{"без всего", "без даты", "без подразделения, сумма 0", "без периода"}
	if !slices.Equal(got, want) {
		t.Errorf("проводки %q, ждали %q", got, want)
	}

	total, err := reader.TransactionsTotal(ctx, id, scope, filter)
	if err != nil || total != (model.TransactionsTotal{Count: 4, SumDash: "12.00"}) {
		t.Errorf("итог %+v: %v", total, err)
	}

	// Отбор не расширяет границу: у руководителя — только его подразделение.
	head := model.TransactionScope{NoItem: true, Divisions: model.Divisions{IDs: make([]int32, 1)}}
	if err = conn.QueryRow(ctx, `SELECT id FROM divisions WHERE name = 'ВИ'`).Scan(&head.Divisions.IDs[0]); err != nil {
		t.Fatal(err)
	}
	if total, err = reader.TransactionsTotal(ctx, id, head, filter); err != nil || total.Count != 2 {
		t.Errorf("руководитель: %+v: %v", total, err)
	}
}
