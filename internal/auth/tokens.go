package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/guregu/null/v6"

	"investudy_bot/internal/model"
	"investudy_bot/internal/repository"
)

// Токены сторонних сервисов — второй способ войти в API, рядом с cookie
// сессии. Токен действует правами своего пользователя (роль, подразделение,
// блокировка читаются на каждом запросе), но админских прав не даёт никогда:
// это решает middleware API по префиксу пути.

// TokenPrefix — начало каждого токена: по нему токен узнаётся в логах,
// конфигах и сканерами секретов.
const TokenPrefix = "inv_"

// maxTokenName — потолок длины имени токена: имя — подпись в списке, не текст.
const maxTokenName = 100

// ErrNoToken — токена нет, он отозван, истёк или его пользователь заблокирован.
var ErrNoToken = errors.New("токен не найден, отозван или истёк")

// TokenProblems — выпуск отвергнут; по пункту на нарушение.
type TokenProblems struct {
	Problems []string
}

func (e TokenProblems) Error() string {
	return "неверные данные токена: " + strings.Join(e.Problems, "; ")
}

// TokenStore — хранилище токенов (реализует repository.Users).
type TokenStore interface {
	UserByID(ctx context.Context, id int64) (model.User, error)
	CreateToken(ctx context.Context, tokenHash []byte, name string, userID, createdBy int64, now time.Time, expires null.Time) (int64, error)
	ListTokens(ctx context.Context) ([]model.APIToken, error)
	TokenByID(ctx context.Context, id int64) (model.APIToken, error)
	RevokeToken(ctx context.Context, id int64, now time.Time) error
	TokenByHash(ctx context.Context, tokenHash []byte) (repository.TokenGrant, error)
	TouchToken(ctx context.Context, id int64, now time.Time) error
}

type Tokens struct {
	store TokenStore
}

func NewTokens(store TokenStore) *Tokens {
	return &Tokens{store: store}
}

// TokenRequest — что задаёт администратор при выпуске.
type TokenRequest struct {
	Name      string
	UserID    int64
	ExpiresAt null.Time
}

// Issued — выпущенный токен. Secret показывается один раз: в базе только хеш.
type Issued struct {
	Secret string
	Token  model.APIToken
}

// Issue выпускает токен от имени администратора actorID.
func (t *Tokens) Issue(ctx context.Context, actorID int64, req TokenRequest, now time.Time) (Issued, error) {
	req.Name = strings.TrimSpace(req.Name)

	var problems []string

	switch n := len([]rune(req.Name)); {
	case n == 0:
		problems = append(problems, "нужно имя: по нему токен узнаётся в списке")
	case n > maxTokenName:
		problems = append(problems, fmt.Sprintf("имя длиннее %d символов", maxTokenName))
	}

	if req.ExpiresAt.Valid && !req.ExpiresAt.Time.After(now) {
		problems = append(problems, "срок действия уже прошёл")
	}

	user, err := t.store.UserByID(ctx, req.UserID)
	switch {
	case errors.Is(err, repository.ErrNotFound):
		problems = append(problems, fmt.Sprintf("пользователя %d нет", req.UserID))
	case err != nil:
		return Issued{}, err
	case user.BlockedAt.Valid:
		problems = append(problems, "пользователь заблокирован: токен не заработал бы")
	}

	if len(problems) > 0 {
		return Issued{}, TokenProblems{Problems: problems}
	}

	raw, _, err := newToken()
	if err != nil {
		return Issued{}, err
	}

	// Хеш — от токена целиком, с префиксом: проверяется ровно то, что прислали.
	secret := TokenPrefix + raw
	hash := hashToken(secret)

	id, err := t.store.CreateToken(ctx, hash, req.Name, req.UserID, actorID, now, req.ExpiresAt)
	if err != nil {
		return Issued{}, err
	}

	token, err := t.store.TokenByID(ctx, id)
	if err != nil {
		return Issued{}, err
	}

	return Issued{Secret: secret, Token: token}, nil
}

func (t *Tokens) List(ctx context.Context) ([]model.APIToken, error) {
	return t.store.ListTokens(ctx)
}

// Revoke отзывает токен; repository.ErrNotFound, если его нет.
func (t *Tokens) Revoke(ctx context.Context, id int64, now time.Time) error {
	return t.store.RevokeToken(ctx, id, now)
}

// Authenticate находит пользователя по токену.
func (t *Tokens) Authenticate(ctx context.Context, secret string, now time.Time) (model.User, error) {
	if !strings.HasPrefix(secret, TokenPrefix) {
		return model.User{}, ErrNoToken
	}

	g, err := t.store.TokenByHash(ctx, hashToken(secret))
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.User{}, ErrNoToken
		}

		return model.User{}, err
	}

	// Блокировка отзывает токены сама, но проверка повторяется здесь:
	// правка в базе руками их не трогает.
	if g.Token.RevokedAt.Valid || g.User.BlockedAt.Valid ||
		(g.Token.ExpiresAt.Valid && !now.Before(g.Token.ExpiresAt.Time)) {
		return model.User{}, ErrNoToken
	}

	// Отметка не на каждом запросе — по той же причине, что продление сессии.
	if !g.Token.LastUsedAt.Valid || now.Sub(g.Token.LastUsedAt.Time) >= touchEvery {
		if err = t.store.TouchToken(ctx, g.Token.ID, now); err != nil {
			return model.User{}, err
		}
	}

	return g.User, nil
}
