package repository_test

import (
	"context"
	"testing"

	"github.com/guregu/null/v6"

	"investudy_bot/internal/model"
)

// Каждая колонка листа доезжает в своё поле, пустые остаются пустыми, курс
// не теряет знаков. Проводка без статьи видна только с NoItem, без периода —
// никому.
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
	scope := model.TransactionScope{ItemIDs: []int32{items[0].ID}}
	filter := model.TransactionFilter{From: from, To: to}

	rows, err := reader.Transactions(ctx, id, scope, filter, nil, 10)
	if err != nil || len(rows) != 1 {
		t.Fatalf("строк %d, ждали 1: %v", len(rows), err)
	}

	r := rows[0]
	if !r.Date.Time.Equal(full.Date.Time) || !r.Period.Equal(from) {
		t.Errorf("даты: %s, %s", r.Date.Time, r.Period)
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
	if rows, err = reader.Transactions(ctx, id, model.TransactionScope{}, filter, nil, 10); err != nil || len(rows) != 0 {
		t.Errorf("без видимых статей строк %d: %v", len(rows), err)
	}

	rows, err = reader.Transactions(ctx, id, model.TransactionScope{NoItem: true}, filter, nil, 10)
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
		"видна и без статьи":  {model.TransactionScope{ItemIDs: scope.ItemIDs, NoItem: true}, 2},
		"чужое подразделение": {model.TransactionScope{ItemIDs: scope.ItemIDs, DivisionID: r.Division.ID + 1}, 0},
		"своё подразделение":  {model.TransactionScope{ItemIDs: scope.ItemIDs, DivisionID: r.Division.ID}, 1},
		"ни одной статьи":     {model.TransactionScope{}, 0},
	} {
		rep, err := reader.ClosedReport(ctx, id, c.scope, from, to, nil)
		if err != nil || len(rep) != c.rows {
			t.Errorf("сводка, %s: строк %d, ждали %d: %v", name, len(rep), c.rows, err)
		}
	}
}
