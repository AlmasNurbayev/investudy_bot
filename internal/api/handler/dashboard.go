package handler

import (
	"context"
	"time"

	"investudy_bot/internal/api/oas"
	"investudy_bot/internal/lib/money"
	"investudy_bot/internal/lib/period"
)

// GetDashboard — ряды по компании для всех ролей: границу роли дашборд не
// применяет намеренно (docs/access.md), но сама роль нужна.
func (h *Handler) GetDashboard(ctx context.Context, req oas.GetDashboardRequestObject) (oas.GetDashboardResponseObject, error) {
	if _, err := policy(ctx); err != nil {
		return oas.GetDashboard400JSONResponse{BadRequestJSONResponse: oas.BadRequestJSONResponse{Message: noRole}}, nil
	}

	res, err := h.reports.Dashboard(ctx, deref(req.Params.Snapshot), h.now())
	if msg, ok := noSnapshot(err); ok {
		return oas.GetDashboard404JSONResponse{NotFoundJSONResponse: msg}, nil
	}
	if err != nil {
		return nil, err
	}

	out := oas.GetDashboard200JSONResponse{
		Snapshot:     snapshotRef(res.Snapshot, res.Stale),
		Year:         res.Year,
		PreviousYear: res.Year - 1,
		Months:       make([]oas.DashboardMonth, res.Months),
		TotalMonths:  res.TotalMonths,
		Series:       make([]oas.DashboardSeries, len(res.Series)),
		Incomplete:   res.Incomplete,
	}

	for i := range out.Months {
		m := time.Month(i + 1)
		out.Months[i] = oas.DashboardMonth{Month: i + 1, Title: period.ShortMonth(m), Partial: i+1 == res.Months}
	}

	for i, s := range res.Series {
		out.Series[i] = oas.DashboardSeries{
			Code: oas.DashboardSeriesCode(s.Code), Title: s.Title,
			Current: values(s.Current), Previous: values(s.Previous),
			CurrentTotal: money.Decimal(s.CurrentTotal), PreviousTotal: money.Decimal(s.PreviousTotal),
		}
	}

	return out, nil
}
