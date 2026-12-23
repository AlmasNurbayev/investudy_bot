package handler

import (
	"context"
	"encoding/json"
	"errors"

	"investudy_bot/internal/api/oas"
	"investudy_bot/internal/logger"
	"investudy_bot/internal/model"
	"investudy_bot/internal/settings"
)

func (h *Handler) GetSettings(ctx context.Context, _ oas.GetSettingsRequestObject) (oas.GetSettingsResponseObject, error) {
	s, err := h.settings.Get(ctx)
	if err != nil {
		return nil, err
	}

	return oas.GetSettings200JSONResponse(settingsDTO(s)), nil
}

func (h *Handler) UpdateSettings(ctx context.Context, req oas.UpdateSettingsRequestObject) (oas.UpdateSettingsResponseObject, error) {
	patch := settings.Patch{ClosingDays: req.Body.ClosingDays, ExcludedItems: req.Body.ExcludedItems}

	if p := req.Body.Pnl; p != nil {
		patch.Pnl = &model.PnlSettings{DefaultMonths: p.DefaultMonths, MaxColumns: p.MaxColumns}
	}
	if a := req.Body.Auth; a != nil {
		patch.Auth = &model.AuthSettings{
			SessionTTLDays: a.SessionTtlDays, LoginMaxFailures: a.LoginMaxFailures,
			LoginWindowMinutes: a.LoginWindowMinutes, MinPasswordLength: a.MinPasswordLength,
		}
	}

	s, err := h.settings.Update(ctx, patch)

	var invalid settings.ValidationError
	if errors.As(err, &invalid) {
		return oas.UpdateSettings400JSONResponse{BadRequestJSONResponse: oas.BadRequestJSONResponse{
			Message: "Проверьте настройки", Problems: &invalid.Problems,
		}}, nil
	}
	if err != nil {
		return nil, err
	}

	// Настройки меняют цифры и вход у всех, а истории в таблице нет: кто и что
	// поставил, остаётся только в логе.
	changed, _ := json.Marshal(req.Body)
	logger.INF("settings changed", "user", mustUser(ctx).ID, "changed", string(changed))

	return oas.UpdateSettings200JSONResponse(settingsDTO(s)), nil
}

func settingsDTO(s settings.Settings) oas.Settings {
	items := make([]oas.SettingsItem, len(s.Items))
	for i, it := range s.Items {
		items[i] = oas.SettingsItem{Name: it.Name, Excluded: it.Excluded}
	}

	return oas.Settings{
		ClosingDays: s.ClosingDays,
		Pnl:         oas.PnlSettings{DefaultMonths: s.Pnl.DefaultMonths, MaxColumns: s.Pnl.MaxColumns},
		Auth: oas.AuthSettings{
			SessionTtlDays: s.Auth.SessionTTLDays, LoginMaxFailures: s.Auth.LoginMaxFailures,
			LoginWindowMinutes: s.Auth.LoginWindowMinutes, MinPasswordLength: s.Auth.MinPasswordLength,
		},
		Items: items,
	}
}
