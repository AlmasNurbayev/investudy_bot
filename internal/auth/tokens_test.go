package auth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/guregu/null/v6"

	"investudy_bot/internal/model"
	"investudy_bot/internal/repository"
)

// fakeTokens — память вместо базы.
type fakeTokens struct {
	users   map[int64]model.User
	tokens  map[int64]model.APIToken
	hashes  map[string]int64
	touched int
}

func newFakeTokens() *fakeTokens {
	return &fakeTokens{
		users: map[int64]model.User{
			1: {ID: 1, Login: null.StringFrom("svc"), Role: "cfo"},
			2: {ID: 2, Login: null.StringFrom("gone"), Role: "coo", BlockedAt: null.TimeFrom(t0)},
		},
		tokens: map[int64]model.APIToken{},
		hashes: map[string]int64{},
	}
}

func (f *fakeTokens) UserByID(_ context.Context, id int64) (model.User, error) {
	u, ok := f.users[id]
	if !ok {
		return model.User{}, repository.ErrNotFound
	}

	return u, nil
}

func (f *fakeTokens) CreateToken(
	_ context.Context, h []byte, name string, userID, createdBy int64, now time.Time, expires null.Time,
) (int64, error) {
	id := int64(len(f.tokens) + 1)
	f.tokens[id] = model.APIToken{
		ID: id, Name: name, UserID: userID, CreatedBy: null.IntFrom(createdBy), CreatedAt: now, ExpiresAt: expires,
	}
	f.hashes[string(h)] = id

	return id, nil
}

func (f *fakeTokens) ListTokens(context.Context) ([]model.APIToken, error) { return nil, nil }

func (f *fakeTokens) TokenByID(_ context.Context, id int64) (model.APIToken, error) {
	return f.tokens[id], nil
}

func (f *fakeTokens) RevokeToken(_ context.Context, id int64, now time.Time) error {
	t, ok := f.tokens[id]
	if !ok {
		return repository.ErrNotFound
	}

	if !t.RevokedAt.Valid {
		t.RevokedAt = null.TimeFrom(now)
	}
	f.tokens[id] = t

	return nil
}

func (f *fakeTokens) TokenByHash(_ context.Context, h []byte) (repository.TokenGrant, error) {
	id, ok := f.hashes[string(h)]
	if !ok {
		return repository.TokenGrant{}, repository.ErrNotFound
	}

	t := f.tokens[id]

	return repository.TokenGrant{Token: t, User: f.users[t.UserID]}, nil
}

func (f *fakeTokens) TouchToken(_ context.Context, id int64, now time.Time) error {
	t := f.tokens[id]
	t.LastUsedAt = null.TimeFrom(now)
	f.tokens[id] = t
	f.touched++

	return nil
}

func TestTokenLifecycle(t *testing.T) {
	store := newFakeTokens()
	svc := NewTokens(store)
	ctx := context.Background()

	issued, err := svc.Issue(ctx, 9, TokenRequest{Name: "  BI  ", UserID: 1}, t0)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}

	if !strings.HasPrefix(issued.Secret, TokenPrefix) {
		t.Errorf("токен без префикса: %s", issued.Secret)
	}
	if issued.Token.Name != "BI" || issued.Token.CreatedBy.Int64 != 9 {
		t.Errorf("выпущен %+v", issued.Token)
	}
	for h := range store.hashes {
		if h == issued.Secret {
			t.Fatal("в хранилище лёг сам токен, а не его хеш")
		}
	}

	u, err := svc.Authenticate(ctx, issued.Secret, t0.Add(time.Minute))
	if err != nil || u.ID != 1 {
		t.Fatalf("authenticate: user=%d err=%v", u.ID, err)
	}

	// Отметка об использовании — не на каждом запросе.
	_, _ = svc.Authenticate(ctx, issued.Secret, t0.Add(2*time.Minute))
	if store.touched != 1 {
		t.Errorf("отметок %d, ждали 1", store.touched)
	}
	_, _ = svc.Authenticate(ctx, issued.Secret, t0.Add(10*time.Minute))
	if store.touched != 2 {
		t.Errorf("отметок %d, ждали 2", store.touched)
	}

	// Чужое, без префикса, обрезанное — не пускается.
	for _, bad := range []string{"", "inv_", issued.Secret[len(TokenPrefix):], issued.Secret + "x"} {
		if _, err = svc.Authenticate(ctx, bad, t0); !errors.Is(err, ErrNoToken) {
			t.Errorf("%q пущен: %v", bad, err)
		}
	}

	// Блокировка пользователя закрывает токен даже без отзыва.
	blocked := store.users[1]
	blocked.BlockedAt = null.TimeFrom(t0)
	store.users[1] = blocked
	if _, err = svc.Authenticate(ctx, issued.Secret, t0); !errors.Is(err, ErrNoToken) {
		t.Errorf("токен заблокированного пущен: %v", err)
	}
	blocked.BlockedAt = null.Time{}
	store.users[1] = blocked

	if err = svc.Revoke(ctx, issued.Token.ID, t0); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Authenticate(ctx, issued.Secret, t0.Add(time.Hour)); !errors.Is(err, ErrNoToken) {
		t.Errorf("отозванный токен пущен: %v", err)
	}
	if err = svc.Revoke(ctx, 404, t0); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("отзыв несуществующего: %v", err)
	}
}

func TestTokenExpires(t *testing.T) {
	svc := NewTokens(newFakeTokens())
	ctx := context.Background()

	issued, err := svc.Issue(ctx, 9, TokenRequest{Name: "temp", UserID: 1, ExpiresAt: null.TimeFrom(t0.Add(time.Hour))}, t0)
	if err != nil {
		t.Fatal(err)
	}

	if _, err = svc.Authenticate(ctx, issued.Secret, t0.Add(59*time.Minute)); err != nil {
		t.Errorf("до срока не пущен: %v", err)
	}
	if _, err = svc.Authenticate(ctx, issued.Secret, t0.Add(time.Hour)); !errors.Is(err, ErrNoToken) {
		t.Errorf("истёкший пущен: %v", err)
	}
}

func TestTokenIssueRejects(t *testing.T) {
	svc := NewTokens(newFakeTokens())

	cases := map[string]TokenRequest{
		"без имени":        {Name: "  ", UserID: 1},
		"длинное имя":      {Name: strings.Repeat("я", 101), UserID: 1},
		"нет пользователя": {Name: "x", UserID: 404},
		"заблокированный":  {Name: "x", UserID: 2},
		"срок в прошлом":   {Name: "x", UserID: 1, ExpiresAt: null.TimeFrom(t0)},
	}

	for name, req := range cases {
		var problems TokenProblems
		if _, err := svc.Issue(context.Background(), 9, req, t0); !errors.As(err, &problems) || len(problems.Problems) != 1 {
			t.Errorf("%s: %v", name, err)
		}
	}
}
