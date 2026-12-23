package repository

import (
	"context"
	"fmt"

	"investudy_bot/internal/model"
	"investudy_bot/internal/pnl"
)

// scopeWhere — граница доступа к проводкам: $1 — срез, $2 — видимые статьи,
// $3 — видны ли проводки без статьи, $4 — видимые
// подразделения (NULL — все, см. divisionsArg). Одна на
// все запросы к проводкам: справочник не должен выдать то, чего нет в выдаче.
const scopeWhere = `
	d.snapshot_id = $1
	AND (d.item_id = ANY ($2::int[]) OR ($3::bool AND d.item_id IS NULL))
	AND ($4::int[] IS NULL OR d.division_id = ANY ($4))`

// filterWhere — граница доступа и отборы читателя: $5, $6 — период, $7–$9 —
// статьи, подстатьи, подразделения. Одна на проводки и их сумму.
func filterWhere(gaps bool) string {
	if !gaps {
		return listsWhere + ` AND d.period >= $5 AND d.period < $6`
	}

	// Без периода месяц берётся по дате; нет и её — проводка видна при любом
	// периоде: иначе её не нашёл бы никто.
	return listsWhere + `
		AND (d.date IS NULL OR d.period IS NULL OR d.division_id IS NULL)
		AND (coalesce(d.period, d.date) IS NULL
		     OR (coalesce(d.period, d.date) >= $5 AND coalesce(d.period, d.date) < $6))`
}

const listsWhere = scopeWhere + `
	AND (cardinality($7::int[]) = 0 OR coalesce(d.item_id, 0)     = ANY ($7))
	AND (cardinality($8::int[]) = 0 OR coalesce(d.sub_item_id, 0) = ANY ($8))
	AND (cardinality($9::int[]) = 0 OR coalesce(d.division_id, 0) = ANY ($9))`

// Items — справочник статей целиком. Какие из них видны, решает
// pnl.Structure.VisibleItems: имена сравнивает Go, а не локаль Postgres.
func (r *Reader) Items(ctx context.Context) ([]pnl.Ref, error) {
	rows, err := r.db.Query(ctx, `SELECT id, name FROM items ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list items: %w", err)
	}
	defer rows.Close()

	var out []pnl.Ref
	for rows.Next() {
		var it pnl.Ref
		if err = rows.Scan(&it.ID, &it.Name); err != nil {
			return nil, fmt.Errorf("scan item: %w", err)
		}

		out = append(out, it)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("list items: %w", err)
	}

	return out, nil
}

// Transactions читает до limit проводок среза после ключа after (nil — с начала).
//
// Страницы — по ключу (period, id), а не OFFSET: порядок полный, поэтому
// строка не пропадёт и не повторится, а диапазон period ложится на
// data_snapshot_period_idx. При f.Gaps периода может не быть, и в ключе вместо
// него дата, а без неё — нулевая time.Time: такие строки идут первыми.
func (r *Reader) Transactions(
	ctx context.Context, snapshotID int64, scope model.TransactionScope,
	f model.TransactionFilter, after *model.TransactionKey, limit int,
) ([]model.Transaction, error) {
	// Начало выдачи — ключ (From, 0): id из BIGSERIAL больше нуля, поэтому
	// отдельного запроса «без курсора» не нужно.
	keyExpr, key := "d.period", model.TransactionKey{Period: f.From}
	if f.Gaps {
		keyExpr, key = "coalesce(d.period, d.date, DATE '0001-01-01')", model.TransactionKey{}
	}
	if after != nil {
		key = *after
	}

	query := `
		SELECT d.id, ` + keyExpr + `, d.period, d.date, d.num_oper, d.type_oper,
		       d.debet_val::text, d.credit_val::text, d.ex_rate::text, d.debet::text, d.credit::text,
		       d.sender, d.description, d.bank, d.organization,
		       coalesce(d.division_id, 0), coalesce(dv.name, ''),
		       coalesce(d.item_id, 0),     coalesce(it.name, ''),
		       coalesce(d.sub_item_id, 0), coalesce(si.name, ''),
		       coalesce(d.fin_type_id, 0), coalesce(ft.name, ''),
		       coalesce(d.vid_id, 0),      coalesce(v.name, ''),
		       d.comment1, d.comment2,
		       d.sum_dash::text, d.sum_revenue::text, d.sum_cost::text, d.sum_return::text
		FROM data d
		LEFT JOIN divisions dv ON dv.id = d.division_id
		LEFT JOIN items     it ON it.id = d.item_id
		LEFT JOIN sub_items si ON si.id = d.sub_item_id
		LEFT JOIN fin_types ft ON ft.id = d.fin_type_id
		LEFT JOIN vids      v  ON v.id  = d.vid_id
		WHERE ` + filterWhere(f.Gaps) + `
		  AND (` + keyExpr + `, d.id) > ($10::date, $11::bigint)
		ORDER BY ` + keyExpr + `, d.id
		LIMIT $12`

	rows, err := r.db.Query(ctx, query,
		snapshotID, ids(scope.ItemIDs), scope.NoItem, divisionsArg(scope.Divisions),
		f.From, f.To, ids(f.ItemIDs), ids(f.SubItemIDs), ids(f.DivisionIDs),
		key.Period, key.ID, limit)
	if err != nil {
		return nil, fmt.Errorf("transactions of snapshot %d: %w", snapshotID, err)
	}
	defer rows.Close()

	var out []model.Transaction
	for rows.Next() {
		var t model.Transaction
		if err = rows.Scan(
			&t.ID, &t.Key.Period, &t.Period, &t.Date, &t.NumOper, &t.TypeOper,
			&t.DebetVal, &t.CreditVal, &t.ExRate, &t.Debet, &t.Credit,
			&t.Sender, &t.Description, &t.Bank, &t.Organization,
			&t.Division.ID, &t.Division.Name, &t.Item.ID, &t.Item.Name, &t.SubItem.ID, &t.SubItem.Name,
			&t.FinType.ID, &t.FinType.Name, &t.Vid.ID, &t.Vid.Name,
			&t.Comment1, &t.Comment2,
			&t.SumDash, &t.SumRevenue, &t.SumCost, &t.SumReturn,
		); err != nil {
			return nil, fmt.Errorf("scan transaction: %w", err)
		}

		t.Key.ID = t.ID
		out = append(out, t)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("transactions of snapshot %d: %w", snapshotID, err)
	}

	return out, nil
}

// TransactionsTotal — сколько проводок под отборами и на какую сумму.
func (r *Reader) TransactionsTotal(
	ctx context.Context, snapshotID int64, scope model.TransactionScope, f model.TransactionFilter,
) (model.TransactionsTotal, error) {
	query := `
		SELECT count(*), coalesce(sum(d.sum_dash), 0)::numeric(17,2)::text
		FROM data d
		WHERE ` + filterWhere(f.Gaps)

	var out model.TransactionsTotal
	if err := r.db.QueryRow(ctx, query,
		snapshotID, ids(scope.ItemIDs), scope.NoItem, divisionsArg(scope.Divisions),
		f.From, f.To, ids(f.ItemIDs), ids(f.SubItemIDs), ids(f.DivisionIDs),
	).Scan(&out.Count, &out.SumDash); err != nil {
		return model.TransactionsTotal{}, fmt.Errorf("total of snapshot %d: %w", snapshotID, err)
	}

	return out, nil
}

// Analytics — сочетания «статья / подстатья / подразделение» из видимых
// проводок среза. Из data, а не из sub_items.item_id: то поле справочное, и
// подстатья встречается под несколькими статьями.
//
// Проводки без периода отсеяны: в обычной выдаче Transactions их нет.
func (r *Reader) Analytics(
	ctx context.Context, snapshotID int64, scope model.TransactionScope,
) ([]model.Analytics, error) {
	const query = `
		SELECT DISTINCT
		       coalesce(d.item_id, 0),     coalesce(it.name, ''),
		       coalesce(d.sub_item_id, 0), coalesce(si.name, ''),
		       coalesce(d.division_id, 0), coalesce(dv.name, '')
		FROM data d
		LEFT JOIN items     it ON it.id = d.item_id
		LEFT JOIN sub_items si ON si.id = d.sub_item_id
		LEFT JOIN divisions dv ON dv.id = d.division_id
		WHERE ` + scopeWhere + `
		  AND d.period IS NOT NULL`

	rows, err := r.db.Query(ctx, query, snapshotID, ids(scope.ItemIDs), scope.NoItem, divisionsArg(scope.Divisions))
	if err != nil {
		return nil, fmt.Errorf("analytics of snapshot %d: %w", snapshotID, err)
	}
	defer rows.Close()

	var out []model.Analytics
	for rows.Next() {
		var a model.Analytics
		if err = rows.Scan(&a.Item.ID, &a.Item.Name, &a.SubItem.ID, &a.SubItem.Name,
			&a.Division.ID, &a.Division.Name); err != nil {
			return nil, fmt.Errorf("scan analytics: %w", err)
		}

		out = append(out, a)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("analytics of snapshot %d: %w", snapshotID, err)
	}

	return out, nil
}

// ids — nil уходит в int[] как NULL, и cardinality(NULL) = 0 даёт NULL:
// запрос без отбора вернул бы пустоту.
func ids(in []int32) []int32 {
	if in == nil {
		return []int32{}
	}

	return in
}

// divisionsArg — граница по подразделениям параметром запроса: NULL — все, список —
// только они. Пустой список — ни одного, поэтому NULL уходит лишь при явном All.
func divisionsArg(d model.Divisions) []int32 {
	if d.All {
		return nil
	}

	return ids(d.IDs)
}
