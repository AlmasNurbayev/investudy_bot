package handler

import (
	"context"
	"errors"

	"github.com/guregu/null/v6"

	"investudy_bot/internal/api/oas"
	"investudy_bot/internal/auth"
	"investudy_bot/internal/model"
	"investudy_bot/internal/repository"
)

// Токены сторонних сервисов. Как и остальная админка, закрыты префиксом
// /api/admin/ в middleware; по токену эти ручки недоступны вовсе — выпустить
// новый токен можно только из сессии администратора.

func (h *Handler) ListTokens(ctx context.Context, _ oas.ListTokensRequestObject) (oas.ListTokensResponseObject, error) {
	list, err := h.tokens.List(ctx)
	if err != nil {
		return nil, err
	}

	out := make(oas.ListTokens200JSONResponse, len(list))
	for i, t := range list {
		out[i] = tokenDTO(t)
	}

	return out, nil
}

func (h *Handler) CreateToken(ctx context.Context, req oas.CreateTokenRequestObject) (oas.CreateTokenResponseObject, error) {
	issued, err := h.tokens.Issue(ctx, mustUser(ctx).ID, auth.TokenRequest{
		Name:      req.Body.Name,
		UserID:    req.Body.UserId,
		ExpiresAt: null.TimeFromPtr(req.Body.ExpiresAt),
	}, h.now())

	var invalid auth.TokenProblems
	switch {
	case errors.As(err, &invalid):
		p := invalid.Problems
		return oas.CreateToken400JSONResponse{BadRequestJSONResponse: oas.BadRequestJSONResponse{
			Message: "Проверьте данные токена", Problems: &p,
		}}, nil
	case err != nil:
		return nil, err
	}

	return oas.CreateToken201JSONResponse{Token: issued.Secret, Info: tokenDTO(issued.Token)}, nil
}

func (h *Handler) RevokeToken(ctx context.Context, req oas.RevokeTokenRequestObject) (oas.RevokeTokenResponseObject, error) {
	err := h.tokens.Revoke(ctx, req.Id, h.now())

	switch {
	case errors.Is(err, repository.ErrNotFound):
		return oas.RevokeToken404JSONResponse{NotFoundJSONResponse: oas.NotFoundJSONResponse{Message: "Токен не найден"}}, nil
	case err != nil:
		return nil, err
	}

	return oas.RevokeToken204Response{}, nil
}

func tokenDTO(t model.APIToken) oas.Token {
	return oas.Token{
		Id:         t.ID,
		Name:       t.Name,
		User:       oas.UserRef{Id: t.UserID, Name: t.UserName},
		CreatedBy:  t.CreatedBy.Ptr(),
		CreatedAt:  t.CreatedAt,
		ExpiresAt:  t.ExpiresAt.Ptr(),
		LastUsedAt: t.LastUsedAt.Ptr(),
		RevokedAt:  t.RevokedAt.Ptr(),
	}
}
