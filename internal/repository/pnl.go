package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"investudy_bot/internal/lib/period"
	"investudy_bot/internal/model"
	"investudy_bot/internal/pnl"
)

// PnlStructure читает строки ОПиУ и разметку статей.
func (r *Reader) PnlStructure(ctx context.Context) (pnl.Structure, error) {
	return readStructure(ctx, r.db)
}

// readStructure — строки и разметка одним запросом, а не двумя: у каждого запроса свой
// снимок базы, и правка между ними дала бы отчёту старые строки с новой разметкой.
func readStructure(ctx context.Context, q Querier) (pnl.Structure, error) {
	const query = `
		SELECT (SELECT coalesce(json_agg(l ORDER BY l.sort), '[]') FROM pnl_lines l),
		       (SELECT coalesce(json_object_agg(m.item_name, m.line_id), '{}') FROM pnl_item_map m)`

	var lines, items []byte
	if err := q.QueryRow(ctx, query).Scan(&lines, &items); err != nil {
		return pnl.Structure{}, fmt.Errorf("read pnl structure: %w", err)
	}

	var s pnl.Structure
	if err := errors.Join(json.Unmarshal(lines, &s.Lines), json.Unmarshal(items, &s.Items)); err != nil {
		return pnl.Structure{}, fmt.Errorf("parse pnl structure: %w", err)
	}

	// Пустая структура — не «отчёт из одних неразмеченных», а ненакатанная
	// миграция: сказать надо прямо.
	if len(s.Lines) == 0 {
		return pnl.Structure{}, fmt.Errorf("структура ОПиУ пуста: накатите миграции (migrator -typeTask up)")
	}

	return s, nil
}

// UpdatePnlStructure заменяет структуру на ту, что вернёт change. Другие правки ждут: change
// видит последнюю сохранённую структуру. Отчёты не ждут и до COMMIT видят прежнюю.
//
// Строки с id > 0 остаются собой, остальные заводятся: id из change — временный.
func (u *Users) UpdatePnlStructure(ctx context.Context, change func(current pnl.Structure) (pnl.Structure, error)) error {
	return u.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `LOCK TABLE pnl_lines IN SHARE ROW EXCLUSIVE MODE`); err != nil {
			return fmt.Errorf("lock pnl structure: %w", err)
		}

		current, err := readStructure(ctx, tx)
		if err != nil {
			return err
		}

		next, err := change(current)
		if err != nil {
			return err
		}

		return writeStructure(ctx, tx, next)
	})
}

func writeStructure(ctx context.Context, tx pgx.Tx, s pnl.Structure) error {
	keep := []int32{}
	for _, l := range s.Lines {
		if l.ID > 0 {
			keep = append(keep, l.ID)
		}
	}

	batch := &pgx.Batch{}
	batch.Queue(`DELETE FROM pnl_item_map`)
	batch.Queue(`DELETE FROM pnl_lines WHERE id <> ALL($1)`, keep)
	// Номер и порядок уникальны, и обмен ими между строками споткнулся бы на полпути.
	batch.Queue(`UPDATE pnl_lines SET code = '~' || id, sort = -id`)
	if err := tx.SendBatch(ctx, batch).Close(); err != nil {
		return fmt.Errorf("clear pnl structure: %w", err)
	}

	ids := make(map[int32]int32, len(s.Lines))
	for _, l := range s.Lines {
		expand := make([]string, len(l.Expand))
		for i, d := range l.Expand {
			expand[i] = string(d)
		}

		query, args := `INSERT INTO pnl_lines (code, title, kind, sort, expand) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
			[]any{l.Code, l.Title, string(l.Kind), l.Sort, expand}
		if l.ID > 0 {
			query, args = `UPDATE pnl_lines SET code = $1, title = $2, kind = $3, sort = $4, expand = $5 WHERE id = $6 RETURNING id`,
				append(args, l.ID)
		}

		var id int32
		if err := tx.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			return fmt.Errorf("write pnl line %s: %w", l.Code, err)
		}
		ids[l.ID] = id
	}

	for name, line := range s.Items {
		var id *int32
		if line != nil {
			v := ids[*line]
			id = &v
		}

		if _, err := tx.Exec(ctx, `INSERT INTO pnl_item_map (item_name, line_id) VALUES ($1, $2)`, name, id); err != nil {
			return fmt.Errorf("write pnl item %q: %w", name, err)
		}
	}

	return nil
}

// PnlFacts читает агрегаты ОПиУ по колонкам внутри одной версии среза.
//
// Колонки любой гранулярности — просто список полуинтервалов, поэтому запрос
// один на отчёт, а не по запросу на колонку. divisions — граница по
// подразделениям: фильтр руководителя отдела стоит в WHERE, до
// агрегации: чужие суммы не попадают ни в одну строку и ни в один итог.
//
// Отсечение по period, а не по date: ОПиУ строится по учётным периодам.
func (r *Reader) PnlFacts(
	ctx context.Context, snapshotID int64, cols []period.Range, divisions model.Divisions,
) ([]pnl.Fact, error) {
	// Джойны левые по той же причине, что в ClosedReport: строка без аналитики
	// обязана дойти до движка — без статьи она станет неразмеченной, без
	// подразделения — пустым узлом раскрытия, но не исчезнет.
	//
	// snapshot_id и period в WHERE — под data_snapshot_period_idx.
	const query = `
		SELECT c.idx - 1,
		       coalesce(d.item_id, 0),     coalesce(it.name, ''),
		       coalesce(d.division_id, 0), coalesce(dv.name, ''),
		       coalesce(d.sub_item_id, 0), coalesce(si.name, ''),
		       sum(d.sum_dash)
		FROM data d
		JOIN unnest($2::date[], $3::date[]) WITH ORDINALITY AS c (from_, to_, idx)
		  ON d.period >= c.from_ AND d.period < c.to_
		LEFT JOIN items     it ON it.id = d.item_id
		LEFT JOIN divisions dv ON dv.id = d.division_id
		LEFT JOIN sub_items si ON si.id = d.sub_item_id
		WHERE d.snapshot_id = $1
		  AND d.period >= $5 AND d.period < $6
		  AND ($4::int[] IS NULL OR d.division_id = ANY ($4))
		  AND d.sum_dash IS NOT NULL
		GROUP BY 1, 2, 3, 4, 5, 6, 7`

	if len(cols) == 0 {
		return nil, nil
	}

	froms, tos := make([]time.Time, len(cols)), make([]time.Time, len(cols))
	lo, hi := cols[0].From, cols[0].To
	for i, c := range cols {
		froms[i], tos[i] = c.From, c.To
		if c.From.Before(lo) {
			lo = c.From
		}
		if c.To.After(hi) {
			hi = c.To
		}
	}

	// Охватывающий диапазон ($5, $6) — подсказка планировщику: из одного
	// джойна с unnest он диапазон по period для индекса не выведет.
	rows, err := r.db.Query(ctx, query, snapshotID, froms, tos, divisionsArg(divisions), lo, hi)
	if err != nil {
		return nil, fmt.Errorf("pnl facts for snapshot %d: %w", snapshotID, err)
	}
	defer rows.Close()

	var facts []pnl.Fact
	for rows.Next() {
		var f pnl.Fact
		if err = rows.Scan(&f.Col, &f.ItemID, &f.Item,
			&f.Division.ID, &f.Division.Name, &f.SubItem.ID, &f.SubItem.Name, &f.Sum); err != nil {
			return nil, fmt.Errorf("scan pnl fact: %w", err)
		}

		facts = append(facts, f)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("pnl facts for snapshot %d: %w", snapshotID, err)
	}

	return facts, nil
}
