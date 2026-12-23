package settings

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"investudy_bot/internal/lib/period"
	"investudy_bot/internal/model"
	"investudy_bot/internal/pnl"
	"investudy_bot/internal/repository"
)

// stub — все источники настроек сразу.
type stub struct {
	bot    model.ClosedReportsSettings
	botErr error
	saved  map[string]any
}

func (s *stub) AuthSettings(context.Context) (model.AuthSettings, error) {
	return model.AuthSettings{SessionTTLDays: 90, LoginMaxFailures: 5, LoginWindowMinutes: 15, MinPasswordLength: 10}, nil
}

func (s *stub) SaveSettings(_ context.Context, values map[string]any) error {
	s.saved = values
	return nil
}

func (s *stub) ClosedReportsSettings(context.Context) (model.ClosedReportsSettings, error) {
	return s.bot, s.botErr
}

func (s *stub) Items(context.Context) ([]pnl.Ref, error) {
	return []pnl.Ref{{ID: 1, Name: "перевод"}, {ID: 2, Name: "Займы"}, {ID: 3, Name: "доходы"}}, nil
}

func (s *stub) PnlLimits(context.Context) (period.Limits, error) {
	return period.Limits{MaxColumns: 12, DefaultMonths: 6}, nil
}

func (s *stub) ClosingDays(context.Context) (int, error) { return 20, nil }

func TestItems(t *testing.T) {
	// «будущая» исключена раньше первой проводки: в справочнике её ещё нет.
	st := &stub{bot: model.ClosedReportsSettings{ExcludedItems: []string{" Перевод ", "будущая"}}}
	svc, ctx := New(st, st, st), context.Background()

	got, err := svc.Get(ctx)
	want := []Item{{"будущая", true}, {"доходы", false}, {"Займы", false}, {"перевод", true}}
	if err != nil || !reflect.DeepEqual(got.Items, want) {
		t.Errorf("статьи: %+v %v, ждали %+v", got.Items, err, want)
	}

	// Без строки настройки страница открывается: завести её больше негде.
	st.botErr = repository.ErrSettingNotFound
	st.bot = model.ClosedReportsSettings{}
	if got, err = svc.Get(ctx); err != nil || len(got.Items) != 3 {
		t.Errorf("без настройки: %+v %v", got.Items, err)
	}
}

func TestUpdate(t *testing.T) {
	st := &stub{bot: model.ClosedReportsSettings{ExcludedItems: []string{"перевод", "будущая"}}}
	svc, ctx := New(st, st, st), context.Background()

	days, names := 0, []string{"Займы", " займы", "будущая"}
	if _, err := svc.Update(ctx, Patch{ClosingDays: &days, ExcludedItems: &names}); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"periods":        model.PeriodSettings{ClosingDays: &days},
		"closed_reports": model.ClosedReportsSettings{ExcludedItems: []string{"займы", "будущая"}},
	}
	if !reflect.DeepEqual(st.saved, want) {
		t.Errorf("записано %+v, ждали %+v", st.saved, want)
	}

	// Одно нарушение отменяет всё, и верный раздел рядом с ним — тоже.
	st.saved = nil
	names = []string{"перивод"}
	_, err := svc.Update(ctx, Patch{ClosingDays: &days, ExcludedItems: &names})
	var invalid ValidationError
	if !errors.As(err, &invalid) || len(invalid.Problems) != 1 || st.saved != nil {
		t.Errorf("опечатка в статье: %v, записано %v", err, st.saved)
	}

	if _, err = svc.Update(ctx, Patch{}); !errors.As(err, &invalid) {
		t.Errorf("пустая правка: %v", err)
	}
}

func TestValidate(t *testing.T) {
	days := func(n int) Patch { return Patch{ClosingDays: &n} }
	cols := func(months, columns int) Patch {
		return Patch{Pnl: &model.PnlSettings{DefaultMonths: months, MaxColumns: columns}}
	}
	login := func(ttl, failures, window, length int) Patch {
		return Patch{Auth: &model.AuthSettings{
			SessionTTLDays: ttl, LoginMaxFailures: failures, LoginWindowMinutes: window, MinPasswordLength: length,
		}}
	}

	for _, c := range []struct {
		name  string
		patch Patch
		want  int
	}{
		{"закрыт сразу", days(0), 0},
		{"потолок срока", days(90), 0},
		{"срок с лишним нулём", days(200), 1},
		{"отрицательный срок", days(-1), 1},
		{"поровну", cols(12, 12), 0},
		{"месяцев больше колонок", cols(13, 12), 1},
		{"незаполненные колонки", cols(0, 0), 2},
		{"вход по сиду", login(90, 5, 15, 10), 0},
		{"всё пустое", login(0, 0, 0, 0), 4},
		{"запрёт с одной опечатки", login(90, 1, 15, 10), 1},
	} {
		if got := Validate(c.patch); len(got) != c.want {
			t.Errorf("%s: %v, ждали нарушений: %d", c.name, got, c.want)
		}
	}
}
