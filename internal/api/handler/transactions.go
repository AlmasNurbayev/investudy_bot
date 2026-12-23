package handler

import (
	"context"
	"errors"

	"github.com/guregu/null/v6"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"investudy_bot/internal/api/oas"
	"investudy_bot/internal/lib/snapshot"
	"investudy_bot/internal/model"
	"investudy_bot/internal/pnl"
	"investudy_bot/internal/report"
)

// Строк на странице проводок. Потолок — чтобы одна страница не держала в
// памяти весь срез: десятки тысяч строк забирают обходом по курсору.
const (
	defaultPageRows = 200
	maxPageRows     = 1000
)

func (h *Handler) ListTransactions(ctx context.Context, req oas.ListTransactionsRequestObject) (oas.ListTransactionsResponseObject, error) {
	bad := func(msg string) (oas.ListTransactionsResponseObject, error) {
		return oas.ListTransactions400JSONResponse{BadRequestJSONResponse: oas.BadRequestJSONResponse{Message: msg}}, nil
	}

	pol, err := policy(ctx)
	if err != nil {
		return bad(noRole)
	}

	p := req.Params

	q, msg := transactionQuery(p.From, p.To, model.TransactionFilter{
		ItemIDs: deref(p.Item), SubItemIDs: deref(p.SubItem), DivisionIDs: deref(p.Division), Gaps: deref(p.Gaps),
	}, p.Line, p.Snapshot)
	if msg != "" {
		return bad(msg)
	}

	q.Cursor, q.Limit = deref(p.Cursor), defaultPageRows

	if p.Limit != nil {
		if q.Limit = *p.Limit; q.Limit < 1 || q.Limit > maxPageRows {
			return bad("limit — от 1 до 1000")
		}
	}

	res, err := h.reports.Transactions(ctx, pol, q, h.now())
	if errors.Is(err, report.ErrBadCursor) || errors.Is(err, pnl.ErrNoLine) {
		return bad(err.Error())
	}
	if msg, ok := noSnapshot(err); ok {
		return oas.ListTransactions404JSONResponse{NotFoundJSONResponse: msg}, nil
	}
	if err != nil {
		return nil, err
	}

	out := oas.ListTransactions200JSONResponse{
		Snapshot: snapshotRef(res.Snapshot, res.Stale),
		From:     openapi_types.Date{Time: res.From},
		To:       openapi_types.Date{Time: res.To},
		Items:    make([]oas.Transaction, len(res.Rows)),
	}
	for i, t := range res.Rows {
		out.Items[i] = transactionDTO(t)
	}
	if res.Total != nil {
		out.Total = &oas.TransactionsTotal{Count: res.Total.Count, SumDash: res.Total.SumDash}
	}
	if res.NextCursor != "" {
		out.NextCursor = &res.NextCursor
	}

	return out, nil
}

// transactionQuery — отборы, общие для таблицы и файла. Второе значение — что не так.
func transactionQuery(
	from, to *openapi_types.Date, f model.TransactionFilter, line *string, snapshotID *int64,
) (report.TransactionQuery, string) {
	if (from == nil) != (to == nil) {
		return report.TransactionQuery{}, "from и to задаются вместе"
	}
	if from != nil {
		f.From, f.To = from.Time, to.Time
		if !f.From.Before(f.To) {
			return report.TransactionQuery{}, "from должен быть раньше to: to в период не входит"
		}
	}

	return report.TransactionQuery{SnapshotID: deref(snapshotID), Filter: f, Line: deref(line)}, ""
}

func (h *Handler) GetDictionaries(ctx context.Context, req oas.GetDictionariesRequestObject) (oas.GetDictionariesResponseObject, error) {
	pol, err := policy(ctx)
	if err != nil {
		return oas.GetDictionaries400JSONResponse{BadRequestJSONResponse: oas.BadRequestJSONResponse{Message: noRole}}, nil
	}

	res, err := h.reports.Dictionaries(ctx, pol, deref(req.Params.Snapshot), deref(req.Params.Line))
	if errors.Is(err, pnl.ErrNoLine) {
		return oas.GetDictionaries400JSONResponse{BadRequestJSONResponse: oas.BadRequestJSONResponse{Message: err.Error()}}, nil
	}
	if msg, ok := noSnapshot(err); ok {
		return oas.GetDictionaries404JSONResponse{NotFoundJSONResponse: msg}, nil
	}
	if err != nil {
		return nil, err
	}

	out := oas.GetDictionaries200JSONResponse{
		Snapshot:  snapshotRef(res.Snapshot, res.Stale),
		Items:     make([]oas.DictionaryItem, len(res.Items)),
		Divisions: refs(res.Divisions),
	}
	for i, it := range res.Items {
		out.Items[i] = oas.DictionaryItem{Id: it.ID, Name: it.Name, SubItems: refs(it.SubItems)}
	}

	return out, nil
}

// noSnapshot — ответ 404 на ошибки выбора версии среза; ok = false — ошибка
// другая или её нет.
func noSnapshot(err error) (oas.NotFoundJSONResponse, bool) {
	switch {
	case errors.Is(err, report.ErrSnapshotNotFound):
		return oas.NotFoundJSONResponse{Message: err.Error()}, true
	case errors.Is(err, snapshot.ErrNoSnapshot):
		return oas.NotFoundJSONResponse{Message: "Данных ещё нет: ни одной загрузки из Google Sheets."}, true
	}

	return oas.NotFoundJSONResponse{}, false
}

func snapshotRef(s model.Snapshot, stale bool) oas.SnapshotRef {
	return oas.SnapshotRef{Id: s.ID, TakenAt: s.TakenAt.Time, Stale: stale}
}

func transactionDTO(t model.Transaction) oas.Transaction {
	return oas.Transaction{
		Id: t.ID, Period: datePtr(t.Period), Date: datePtr(t.Date),
		NumOper: t.NumOper.Ptr(), TypeOper: t.TypeOper.Ptr(),
		DebetVal: t.DebetVal.Ptr(), CreditVal: t.CreditVal.Ptr(), ExRate: t.ExRate.Ptr(),
		Debet: t.Debet.Ptr(), Credit: t.Credit.Ptr(),
		Sender: t.Sender.Ptr(), Description: t.Description.Ptr(), Bank: t.Bank.Ptr(), Organization: t.Organization.Ptr(),
		Division: refPtr(t.Division), Item: refPtr(t.Item), SubItem: refPtr(t.SubItem),
		FinType: refPtr(t.FinType), Vid: refPtr(t.Vid),
		Comment1: t.Comment1.Ptr(), Comment2: t.Comment2.Ptr(),
		SumDash: t.SumDash.Ptr(), SumRevenue: t.SumRevenue.Ptr(), SumCost: t.SumCost.Ptr(), SumReturn: t.SumReturn.Ptr(),
	}
}

func datePtr(t null.Time) *openapi_types.Date {
	if !t.Valid {
		return nil
	}

	return &openapi_types.Date{Time: t.Time}
}

// refPtr — nil для незаполненной ячейки (ID = 0).
func refPtr(r model.Ref) *oas.Ref {
	if r.ID == 0 {
		return nil
	}

	return &oas.Ref{Id: r.ID, Name: r.Name}
}

func refs(in []model.Ref) []oas.Ref {
	out := make([]oas.Ref, len(in))
	for i, r := range in {
		out[i] = oas.Ref{Id: r.ID, Name: r.Name}
	}

	return out
}

func deref[T any](p *T) T {
	if p == nil {
		var zero T
		return zero
	}

	return *p
}
