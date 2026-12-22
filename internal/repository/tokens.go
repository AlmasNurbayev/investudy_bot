package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/guregu/null/v6"
	"github.com/jackc/pgx/v5"

	"investudy_bot/internal/model"
)

// Токены сторонних сервисов (api_tokens) — рядом с сессиями в Users: это
// тот же вопрос «чьими правами идёт запрос», только без входа по паролю.

const tokenColumns = `
	t.id, t.name, t.user_id, coalesce(tu.login, tu.username, tu.telegram_id::text, ''),
	t.created_by, t.created_at, t.expires_at, t.last_used_at, t.revoked_at`

func scanToken(row pgx.Row) (model.APIToken, error) {
	var t model.APIToken

	err := row.Scan(
		&t.ID, &t.Name, &t.UserID, &t.UserName,
		&t.CreatedBy, &t.CreatedAt, &t.ExpiresAt, &t.LastUsedAt, &t.RevokedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.APIToken{}, ErrNotFound
	}

	return t, err
}

// CreateToken сохраняет выпущенный токен; в базе только хеш.
func (r *Users) CreateToken(
	ctx context.Context, tokenHash []byte, name string, userID, createdBy int64, now time.Time, expires null.Time,
) (int64, error) {
	const query = `
		INSERT INTO api_tokens (token_hash, name, user_id, created_by, created_at, expires_at)
		VALUES ($1, $2, $3, nullif($4, 0), $5, $6)
		RETURNING id`

	var id int64
	if err := r.db.QueryRow(ctx, query, tokenHash, name, userID, createdBy, now, expires).Scan(&id); err != nil {
		return 0, fmt.Errorf("create token: %w", err)
	}

	return id, nil
}

// ListTokens — все токены, отозванные тоже: кто и когда ходил в API,
// должно оставаться видно.
func (r *Users) ListTokens(ctx context.Context) ([]model.APIToken, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+tokenColumns+` FROM api_tokens t JOIN users tu ON tu.id = t.user_id ORDER BY t.id`)
	if err != nil {
		return nil, fmt.Errorf("list tokens: %w", err)
	}
	defer rows.Close()

	var out []model.APIToken
	for rows.Next() {
		t, err := scanToken(rows)
		if err != nil {
			return nil, fmt.Errorf("scan token: %w", err)
		}

		out = append(out, t)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("list tokens: %w", err)
	}

	return out, nil
}

// TokenByID — токен по id; ErrNotFound, если нет.
func (r *Users) TokenByID(ctx context.Context, id int64) (model.APIToken, error) {
	t, err := scanToken(r.db.QueryRow(ctx,
		`SELECT `+tokenColumns+` FROM api_tokens t JOIN users tu ON tu.id = t.user_id WHERE t.id = $1`, id))
	if err != nil && !errors.Is(err, ErrNotFound) {
		return model.APIToken{}, fmt.Errorf("token %d: %w", id, err)
	}

	return t, err
}

// RevokeToken отзывает токен. Повторный отзыв время первого не сдвигает;
// ErrNotFound, если токена нет.
func (r *Users) RevokeToken(ctx context.Context, id int64, now time.Time) error {
	tag, err := r.db.Exec(ctx,
		`UPDATE api_tokens SET revoked_at = coalesce(revoked_at, $2) WHERE id = $1`, id, now)
	if err != nil {
		return fmt.Errorf("revoke token: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}

	return nil
}

// TokenGrant — токен вместе с пользователем, чьими правами он действует.
type TokenGrant struct {
	Token model.APIToken
	User  model.User
}

// TokenByHash находит токен по хешу; ErrNotFound, если нет. Пользователь
// читается заново на каждом запросе, как у сессии: роль, подразделение и
// блокировка действуют сразу. Отзыв и срок проверяет вызывающий.
func (r *Users) TokenByHash(ctx context.Context, tokenHash []byte) (TokenGrant, error) {
	var g TokenGrant

	u, err := scanUser(r.db.QueryRow(ctx,
		`SELECT `+userColumns+`, `+tokenColumns+`
		 FROM api_tokens t
		 JOIN users tu ON tu.id = t.user_id
		 JOIN users u ON u.id = t.user_id
		 LEFT JOIN divisions dv ON dv.id = u.division_id
		 WHERE t.token_hash = $1`, tokenHash),
		&g.Token.ID, &g.Token.Name, &g.Token.UserID, &g.Token.UserName,
		&g.Token.CreatedBy, &g.Token.CreatedAt, &g.Token.ExpiresAt, &g.Token.LastUsedAt, &g.Token.RevokedAt,
	)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return TokenGrant{}, err
		}

		return TokenGrant{}, fmt.Errorf("token by hash: %w", err)
	}

	g.User = u

	return g, nil
}

// TouchToken отмечает последнее обращение по токену.
func (r *Users) TouchToken(ctx context.Context, id int64, now time.Time) error {
	if _, err := r.db.Exec(ctx, `UPDATE api_tokens SET last_used_at = $2 WHERE id = $1`, id, now); err != nil {
		return fmt.Errorf("touch token: %w", err)
	}

	return nil
}
