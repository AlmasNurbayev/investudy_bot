package handler

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"investudy_bot/internal/access"
	"investudy_bot/internal/api/oas"
	"investudy_bot/internal/export"
	"investudy_bot/internal/lib/money"
	"investudy_bot/internal/model"
	"investudy_bot/internal/pnl"
	"investudy_bot/internal/report"
)

const dateFormat = "02.01.2006"

// ExportTransactions отдаёт проводки файлом. Файл собирается целиком до первого
// байта ответа: ошибка посреди выгрузки должна быть ошибкой, а не обрезанным файлом.
func (h *Handler) ExportTransactions(ctx context.Context, req oas.ExportTransactionsRequestObject) (oas.ExportTransactionsResponseObject, error) {
	bad := func(msg string) (oas.ExportTransactionsResponseObject, error) {
		return oas.ExportTransactions400JSONResponse{BadRequestJSONResponse: oas.BadRequestJSONResponse{Message: msg}}, nil
	}

	pol, err := policy(ctx)
	if err != nil {
		return bad(noRole)
	}

	p := req.Params
	if p.Format != oas.Xlsx && p.Format != oas.Pdf {
		return bad("format — xlsx или pdf")
	}

	fields := make([]string, 0, len(deref(p.Fields)))
	for _, f := range deref(p.Fields) {
		fields = append(fields, string(f))
	}

	cols := export.Columns(fields)
	for _, f := range fields {
		if !slices.ContainsFunc(cols, func(c export.Column) bool { return c.ID == f }) {
			return bad(fmt.Sprintf("нет колонки %q", f))
		}
	}

	q, msg := transactionQuery(p.From, p.To, model.TransactionFilter{
		ItemIDs: deref(p.Item), SubItemIDs: deref(p.SubItem), DivisionIDs: deref(p.Division), Gaps: deref(p.Gaps),
	}, p.Line, p.Snapshot)
	if msg != "" {
		return bad(msg)
	}

	first, rows, err := h.reports.Export(ctx, pol, q, h.now())
	if errors.Is(err, pnl.ErrNoLine) {
		return bad(err.Error())
	}
	if msg, ok := noSnapshot(err); ok {
		return oas.ExportTransactions404JSONResponse{NotFoundJSONResponse: msg}, nil
	}
	if err != nil {
		return nil, err
	}

	// Файлы собираются по одному: PDF на весь срез занимает сотни мегабайт, и
	// несколько сразу не влезли бы в память. Каждый — это секунды.
	select {
	case h.exports <- struct{}{}:
		defer func() { <-h.exports }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	var buf bytes.Buffer

	// Последний день периода, а не первый после него: так его и называет человек.
	from, to := first.From, first.To.AddDate(0, 0, -1)
	disposition := fmt.Sprintf(`attachment; filename="provodki_%s_%s.%s"`, from.Format("2006-01-02"), to.Format("2006-01-02"), p.Format)
	headers := oas.ExportTransactions200ResponseHeaders{ContentDisposition: &disposition}

	if p.Format == oas.Xlsx {
		if err = export.XLSX(&buf, cols, rows); err != nil {
			return nil, err
		}

		return oas.ExportTransactions200ApplicationvndOpenxmlformatsOfficedocumentSpreadsheetmlSheetResponse{
			Body: &buf, Headers: headers, ContentLength: int64(buf.Len()),
		}, nil
	}

	details, err := h.exportDetails(ctx, pol, first, q)
	if err != nil {
		return nil, err
	}

	info := export.Info{
		Title:   fmt.Sprintf("Проводки за %s–%s", from.Format(dateFormat), to.Format(dateFormat)),
		Details: details,
	}
	if err = export.PDF(&buf, info, cols, rows); err != nil {
		return nil, err
	}

	return oas.ExportTransactions200ApplicationpdfResponse{Body: &buf, Headers: headers, ContentLength: int64(buf.Len())}, nil
}

// exportDetails — подпись под заголовком PDF: напечатанный лист живёт отдельно от
// сайта, и без отборов часть проводок приняли бы за все.
func (h *Handler) exportDetails(ctx context.Context, pol access.Policy, first report.Transactions, q report.TransactionQuery) (string, error) {
	parts := []string{
		"Загружено " + first.Snapshot.TakenAt.Time.Local().Format("02.01.2006 15:04"),
		fmt.Sprintf("проводок %d на сумму %s", first.Total.Count, money.FormatDecimal(first.Total.SumDash)),
	}

	if q.Line != "" {
		parts = append(parts, "строка ОПиУ "+q.Line)
	}

	f := q.Filter
	if len(f.ItemIDs)+len(f.SubItemIDs)+len(f.DivisionIDs) > 0 {
		dicts, err := h.reports.Dictionaries(ctx, pol, first.Snapshot.ID, "")
		if err != nil {
			return "", err
		}

		items, subs := make([]model.Ref, len(dicts.Items)), []model.Ref{}
		for i, it := range dicts.Items {
			items[i] = it.Ref
			subs = append(subs, it.SubItems...)
		}

		parts = append(parts, chosen("статья", f.ItemIDs, items)...)
		parts = append(parts, chosen("подстатья", f.SubItemIDs, subs)...)
		parts = append(parts, chosen("подразделение", f.DivisionIDs, dicts.Divisions)...)
	}

	if f.Gaps {
		parts = append(parts, "только без даты, периода или подразделения")
	}

	return strings.Join(parts, "; "), nil
}

// chosen — «статья: доходы, перевод»; пусто, если отбора нет.
func chosen(title string, ids []int32, refs []model.Ref) []string {
	if len(ids) == 0 {
		return nil
	}

	names := make([]string, len(ids))
	for i, id := range ids {
		// Id вне справочника — чужой или устаревший: проводок по нему нет.
		names[i] = fmt.Sprintf("№ %d", id)
		if id == 0 {
			names[i] = "не заполнено"
		}
		if j := slices.IndexFunc(refs, func(r model.Ref) bool { return r.ID == id }); j >= 0 {
			names[i] = refs[j].Name
		}
	}

	return []string{title + ": " + strings.Join(names, ", ")}
}
