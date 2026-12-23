package handler

import (
	"context"
	"encoding/json"
	"errors"

	"investudy_bot/internal/access"
	"investudy_bot/internal/api/oas"
	"investudy_bot/internal/logger"
	"investudy_bot/internal/pnl"
	"investudy_bot/internal/structure"
)

func (h *Handler) GetPnlStructure(ctx context.Context, _ oas.GetPnlStructureRequestObject) (oas.GetPnlStructureResponseObject, error) {
	v, err := h.structure.Get(ctx)
	if err != nil {
		return nil, err
	}

	return oas.GetPnlStructure200JSONResponse(structureDTO(v)), nil
}

func (h *Handler) PreviewPnlStructure(ctx context.Context, req oas.PreviewPnlStructureRequestObject) (oas.PreviewPnlStructureResponseObject, error) {
	// Без роли цифр не будет, но состав строк и доступ проверить можно.
	var pol *access.Policy
	if p, err := policy(ctx); err == nil {
		pol = &p
	}

	p, err := h.structure.Preview(ctx, pol, draft(*req.Body), h.now())

	var invalid structure.ValidationError
	switch {
	case errors.As(err, &invalid):
		return oas.PreviewPnlStructure400JSONResponse{BadRequestJSONResponse: badStructure(invalid)}, nil
	case errors.Is(err, structure.ErrChanged):
		return oas.PreviewPnlStructure409JSONResponse(structureChanged()), nil
	case err != nil:
		return nil, err
	}

	out := oas.PreviewPnlStructure200JSONResponse{
		HasFigures:     !p.NoFigures,
		Limited:        p.Limited,
		Years:          append([]int{}, p.Years...),
		Lines:          make([]oas.PnlLineChange, len(p.Lines)),
		UnmappedBefore: values(p.Unmapped[0]),
		UnmappedAfter:  values(p.Unmapped[1]),
		Access:         make([]oas.PnlAccessChange, len(p.Access)),
	}

	for i, l := range p.Lines {
		status := oas.Same
		switch {
		case l.Added:
			status = oas.Added
		case l.Removed:
			status = oas.Removed
		}

		out.Lines[i] = oas.PnlLineChange{
			Code: l.Code, Title: l.Title, Kind: oas.PnlLineChangeKind(l.Kind), Status: status,
			Before: values(l.Before), After: values(l.After),
		}
	}

	for i, a := range p.Access {
		out.Access[i] = oas.PnlAccessChange{Role: oas.Role(a.Role), Opened: a.Opened, Closed: a.Closed}
	}

	return out, nil
}

func (h *Handler) UpdatePnlStructure(ctx context.Context, req oas.UpdatePnlStructureRequestObject) (oas.UpdatePnlStructureResponseObject, error) {
	v, before, err := h.structure.Save(ctx, draft(*req.Body))

	var invalid structure.ValidationError
	switch {
	case errors.As(err, &invalid):
		return oas.UpdatePnlStructure400JSONResponse{BadRequestJSONResponse: badStructure(invalid)}, nil
	case errors.Is(err, structure.ErrChanged):
		return oas.UpdatePnlStructure409JSONResponse(structureChanged()), nil
	case err != nil:
		return nil, err
	}

	// Истории в базе нет, а правка меняет отчёт у всех: прежняя структура целиком
	// остаётся в логе, по ней её можно вернуть.
	was, _ := json.Marshal(before)
	logger.INF("pnl structure changed", "user", mustUser(ctx).ID, "before", string(was))

	return oas.UpdatePnlStructure200JSONResponse(structureDTO(v)), nil
}

func badStructure(e structure.ValidationError) oas.BadRequestJSONResponse {
	return oas.BadRequestJSONResponse{Message: "Проверьте структуру", Problems: &e.Problems}
}

func structureChanged() oas.Error {
	return oas.Error{Message: "Пока вы правили, структуру изменил другой администратор. Обновите страницу и повторите правку."}
}

func draft(b oas.PnlStructureDraft) structure.Draft {
	d := structure.Draft{Version: b.Version, Lines: make([]pnl.Line, len(b.Lines))}

	for i, l := range b.Lines {
		line := pnl.Line{Code: l.Code, Title: l.Title, Kind: pnl.Kind(l.Kind)}
		if l.Id != nil {
			line.ID = *l.Id
		}
		for _, dim := range l.Expand {
			line.Expand = append(line.Expand, pnl.Dim(dim))
		}

		d.Lines[i] = line
	}

	for _, it := range b.Items {
		if it.Status == oas.PnlStructureItemStatusUnmapped {
			continue
		}

		item := structure.Item{Name: it.Name, Excluded: it.Status == oas.PnlStructureItemStatusExcluded}
		if it.Section != nil {
			item.Section = *it.Section
		}

		d.Items = append(d.Items, item)
	}

	return d
}

func structureDTO(v structure.View) oas.PnlStructure {
	out := oas.PnlStructure{
		Version: v.Version,
		Lines:   make([]oas.PnlStructureLine, len(v.Lines)),
		Items:   make([]oas.PnlStructureItem, len(v.Items)),
		Locked:  v.Locked,
	}

	for i, l := range v.Lines {
		expand := make([]oas.PnlDim, len(l.Expand))
		for j, dim := range l.Expand {
			expand[j] = oas.PnlDim(dim)
		}

		out.Lines[i] = oas.PnlStructureLine{Id: &l.ID, Code: l.Code, Title: l.Title, Kind: oas.PnlStructureLineKind(l.Kind), Expand: expand}
	}

	for i, it := range v.Items {
		item := oas.PnlStructureItem{Name: it.Name, Status: oas.PnlStructureItemStatusUnmapped}
		switch {
		case it.Excluded:
			item.Status = oas.PnlStructureItemStatusExcluded
		case it.Section != "":
			item.Status, item.Section = oas.PnlStructureItemStatusSection, &it.Section
		}

		out.Items[i] = item
	}

	return out
}
