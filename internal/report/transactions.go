package report

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"iter"
	"slices"
	"time"

	"investudy_bot/internal/access"
	"investudy_bot/internal/model"
)

// ErrBadCursor — курсор испорчен или противоречит параметрам запроса.
var ErrBadCursor = errors.New("курсор не подходит к запросу: начните с первой страницы")

// TransactionQuery — запрос страницы проводок.
type TransactionQuery struct {
	// SnapshotID = 0 — рабочая версия, а с курсором — версия курсора.
	SnapshotID int64
	// Filter: нулевые From и To — период курсора, без него — текущий месяц.
	Filter model.TransactionFilter
	// Line — код строки ОПиУ: только проводки, из которых она складывается; "" — все.
	Line string
	// Cursor — next_cursor прошлой страницы; "" — первая.
	Cursor string
	Limit  int
}

// Transactions — страница проводок.
type Transactions struct {
	Snapshot model.Snapshot
	Stale    bool
	From, To time.Time
	Rows     []model.Transaction
	// Total — итог по отборам; только на первой странице, дальше он тот же.
	Total *model.TransactionsTotal
	// NextCursor — "" на последней странице.
	NextCursor string
}

// cursor — место, где кончилась страница. Версия среза и период внутри: новая
// загрузка или смена месяца посреди обхода иначе сложила бы страницы из
// разных данных. Прав курсор не несёт — граница доступа считается заново.
type cursor struct {
	Snapshot int64     `json:"s"`
	From     time.Time `json:"f"`
	To       time.Time `json:"t"`
	Period   time.Time `json:"p"`
	ID       int64     `json:"i"`
}

func (c cursor) encode() (string, error) {
	b, err := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(b), err
}

func decodeCursor(s string) (cursor, error) {
	var c cursor

	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil || json.Unmarshal(b, &c) != nil || c.Snapshot <= 0 {
		return cursor{}, ErrBadCursor
	}

	return c, nil
}

// Transactions отдаёт страницу проводок, видимых при политике policy.
func (s *Service) Transactions(
	ctx context.Context, policy access.Policy, q TransactionQuery, now time.Time,
) (Transactions, error) {
	var after *model.TransactionKey

	noPeriod := q.Filter.From.IsZero() && q.Filter.To.IsZero()

	if q.Cursor != "" {
		c, err := decodeCursor(q.Cursor)
		if err != nil {
			return Transactions{}, err
		}

		if (q.SnapshotID != 0 && q.SnapshotID != c.Snapshot) ||
			(!noPeriod && (!q.Filter.From.Equal(c.From) || !q.Filter.To.Equal(c.To))) {
			return Transactions{}, ErrBadCursor
		}

		q.SnapshotID, q.Filter.From, q.Filter.To = c.Snapshot, c.From, c.To
		after = &model.TransactionKey{Period: c.Period, ID: c.ID}
	} else if noPeriod {
		q.Filter.From = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
		q.Filter.To = q.Filter.From.AddDate(0, 1, 0)
	}

	current, stale, err := s.resolve(ctx, q.SnapshotID)
	if err != nil {
		return Transactions{}, err
	}

	scope, err := s.scope(ctx, policy, q.Line)
	if err != nil {
		return Transactions{}, err
	}

	// На строку больше: по ней видно, есть ли следующая страница.
	rows, err := s.reader.Transactions(ctx, current.ID, scope, q.Filter, after, q.Limit+1)
	if err != nil {
		return Transactions{}, err
	}

	out := Transactions{Snapshot: current, Stale: stale, From: q.Filter.From, To: q.Filter.To, Rows: rows}

	if after == nil {
		total, err := s.reader.TransactionsTotal(ctx, current.ID, scope, q.Filter)
		if err != nil {
			return Transactions{}, err
		}

		out.Total = &total
	}

	if len(rows) > q.Limit {
		out.Rows = rows[:q.Limit]
		last := out.Rows[q.Limit-1].Key

		out.NextCursor, err = cursor{
			Snapshot: current.ID, From: out.From, To: out.To, Period: last.Period, ID: last.ID,
		}.encode()
		if err != nil {
			return Transactions{}, err
		}
	}

	return out, nil
}

// DictionaryItem — статья и подстатьи, которые стоят под ней в проводках.
type DictionaryItem struct {
	model.Ref
	SubItems []model.Ref
}

// Dictionaries — значения для отборов.
type Dictionaries struct {
	Snapshot  model.Snapshot
	Stale     bool
	Items     []DictionaryItem
	Divisions []model.Ref
}

// Dictionaries собирает справочники из видимых проводок среза: имя чужого
// подразделения или закрытой статьи — тоже данные, которых роли не положено.
// line — код строки ОПиУ: только значения из её проводок; "" — из всех видимых.
func (s *Service) Dictionaries(ctx context.Context, policy access.Policy, snapshotID int64, line string) (Dictionaries, error) {
	current, stale, err := s.resolve(ctx, snapshotID)
	if err != nil {
		return Dictionaries{}, err
	}

	scope, err := s.scope(ctx, policy, line)
	if err != nil {
		return Dictionaries{}, err
	}

	rows, err := s.reader.Analytics(ctx, current.ID, scope)
	if err != nil {
		return Dictionaries{}, err
	}

	items, divisions := map[model.Ref]map[model.Ref]bool{}, map[model.Ref]bool{}
	for _, a := range rows {
		if a.Division.ID != 0 {
			divisions[a.Division] = true
		}
		if a.Item.ID == 0 {
			continue
		}

		if items[a.Item] == nil {
			items[a.Item] = map[model.Ref]bool{}
		}
		if a.SubItem.ID != 0 {
			items[a.Item][a.SubItem] = true
		}
	}

	out := Dictionaries{Snapshot: current, Stale: stale, Divisions: sorted(divisions)}
	for item, subs := range items {
		out.Items = append(out.Items, DictionaryItem{Ref: item, SubItems: sorted(subs)})
	}
	slices.SortFunc(out.Items, func(a, b DictionaryItem) int { return cmp.Compare(a.Name, b.Name) })

	return out, nil
}

// scope переводит политику в границу проводок. line сужает её до статей одной
// строки ОПиУ: строка сама стоит внутри границы, поэтому расширить её не может.
func (s *Service) scope(ctx context.Context, policy access.Policy, line string) (model.TransactionScope, error) {
	structure, err := s.reader.PnlStructure(ctx)
	if err != nil {
		return model.TransactionScope{}, err
	}

	items, err := s.reader.Items(ctx)
	if err != nil {
		return model.TransactionScope{}, err
	}

	if line != "" {
		ids, err := structure.LineItems(items, line, policy.LastLine)
		if err != nil {
			return model.TransactionScope{}, err
		}

		return model.TransactionScope{ItemIDs: ids, DivisionID: policy.DivisionID}, nil
	}

	visible, err := structure.VisibleItems(items, policy.LastLine, policy.ShowUnmapped)
	if err != nil {
		return model.TransactionScope{}, err
	}

	if policy.AllData {
		// Вся таблица, включая статьи, намеренно исключённые из ОПиУ.
		visible = make([]int32, len(items))
		for i, it := range items {
			visible[i] = it.ID
		}
	}

	return model.TransactionScope{
		ItemIDs: visible, NoItem: policy.ShowUnmapped, DivisionID: policy.DivisionID,
	}, nil
}

func sorted(set map[model.Ref]bool) []model.Ref {
	out := make([]model.Ref, 0, len(set))
	for r := range set {
		out = append(out, r)
	}
	slices.SortFunc(out, func(a, b model.Ref) int { return cmp.Compare(a.Name, b.Name) })

	return out
}

// exportPage — строк в одном чтении выгрузки.
const exportPage = 1000

// Export — все проводки под отборами: первая страница с итогом и обход всех строк.
//
// Обход — теми же страницами, что и таблица, поэтому граница доступа и отборы у
// файла и таблицы одни, а срез с периодом держит курсор.
func (s *Service) Export(
	ctx context.Context, policy access.Policy, q TransactionQuery, now time.Time,
) (Transactions, iter.Seq2[model.Transaction, error], error) {
	q.Limit = exportPage

	first, err := s.Transactions(ctx, policy, q, now)
	if err != nil {
		return Transactions{}, nil, err
	}

	return first, func(yield func(model.Transaction, error) bool) {
		for page := first; ; {
			for _, t := range page.Rows {
				if !yield(t, nil) {
					return
				}
			}

			if page.NextCursor == "" {
				return
			}

			q.Cursor = page.NextCursor

			var err error
			if page, err = s.Transactions(ctx, policy, q, now); err != nil {
				yield(model.Transaction{}, err)
				return
			}
		}
	}, nil
}
