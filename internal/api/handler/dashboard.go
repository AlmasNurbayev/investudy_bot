package handler

import (
	"context"
	"time"

	"investudy_bot/internal/api/oas"
	"investudy_bot/internal/lib/money"
	"investudy_bot/internal/lib/period"
)

// GetDashboard — ряды по компании и выручка подразделений для всех ролей: границу роли дашборд не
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
		Snapshot:        snapshotRef(res.Snapshot, res.Stale),
		Years:           make([]oas.DashboardYear, len(res.Years)),
		Months:          make([]oas.DashboardMonth, 12),
		TotalMonths:     res.TotalMonths,
		ClosingDays:     res.ClosingDays,
		Series:          make([]oas.DashboardSeries, len(res.Series)),
		DivisionRevenue: make([]oas.DashboardMonthRevenue, len(res.Revenue)),
		Incomplete:      res.Incomplete,
	}

	for i, m := range res.Revenue {
		divisions := make([]oas.DivisionRevenue, len(m.Divisions))
		for j, d := range m.Divisions {
			divisions[j] = oas.DivisionRevenue{Name: d.Name, Sum: money.Decimal(d.Sum)}
			if d.ID != 0 {
				divisions[j].Id = &d.ID
			}
		}

		out.DivisionRevenue[i] = oas.DashboardMonthRevenue{
			Month: m.Month.Key, Title: m.Month.Title, Closed: m.Closed, Total: money.Decimal(m.Total), Divisions: divisions,
		}
	}

	for i, y := range res.Years {
		out.Years[i] = oas.DashboardYear{Year: y.Year, HasData: y.HasData}
	}

	for i := range out.Months {
		m := time.Month(i + 1)
		out.Months[i] = oas.DashboardMonth{Month: i + 1, Title: period.ShortMonth(m), Started: i < res.Started, Closed: i < res.TotalMonths}
	}

	for i, s := range res.Series {
		years := make([]oas.DashboardYearValues, len(s.Years))
		for j, y := range s.Years {
			years[j] = oas.DashboardYearValues{Year: res.Years[j].Year, Values: values(y.Values), Total: money.Decimal(y.Total)}
		}

		out.Series[i] = oas.DashboardSeries{Code: oas.DashboardSeriesCode(s.Code), Title: s.Title, Years: years}
	}

	return out, nil
}
