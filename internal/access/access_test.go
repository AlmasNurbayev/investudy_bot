package access

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"investudy_bot/internal/model"
)

func TestFor(t *testing.T) {
	all := model.Divisions{All: true}

	cases := map[string]struct {
		user User
		want Policy
	}{
		"руководитель — до валовой и своё подразделение": {
			User{Role: DivisionHead, DivisionIDs: []int32{7, 9}},
			Policy{LastLine: "1", Divisions: model.Divisions{IDs: []int32{7, 9}}},
		},
		"опердир — до операционной": {User{Role: COO}, Policy{LastLine: "4", Divisions: all}},
		"коммерческий — до чистой":  {User{Role: CCO}, Policy{LastLine: "6", Divisions: all}},
		"учредитель — всё":          {User{Role: Founder}, Policy{Divisions: all, ShowUnmapped: true, AllData: true}},
		"финдир — всё":              {User{Role: CFO}, Policy{Divisions: all, ShowUnmapped: true, AllData: true}},
		// Подразделение у не-руководителя ничего не ограничивает: база такого
		// не пустит, но если пустит — не сужать же финдиру отчёт молча.
		"подразделение у опердира игнорируется": {User{Role: COO, DivisionIDs: []int32{7}}, Policy{LastLine: "4", Divisions: all}},
		// Администратор — признак, а не роль: глубину отчёта он не меняет.
		"админ-опердир не видит исключённые": {
			User{Role: COO, IsAdmin: true}, Policy{LastLine: "4", Divisions: all, ShowUnmapped: true},
		},
		"админ-руководитель видит неразмеченные, но не глубже": {
			User{Role: DivisionHead, DivisionIDs: []int32{7}, IsAdmin: true},
			Policy{LastLine: "1", Divisions: model.Divisions{IDs: []int32{7}}, ShowUnmapped: true},
		},
	}

	for name, c := range cases {
		got, err := For(c.user)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}

		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v, ждали %+v", name, got, c.want)
		}
	}
}

func TestForRejects(t *testing.T) {
	if _, err := For(User{Role: "viewer"}); err == nil {
		t.Error("неизвестная роль получила политику")
	}

	if _, err := For(User{Role: DivisionHead}); !errors.Is(err, ErrNoDivision) {
		t.Errorf("руководитель без подразделения: %v", err)
	}
}

// Выбор подразделения сужает видимое, но не расширяет; пустая граница не открывает ничего.
func TestPolicyDivision(t *testing.T) {
	own, all := model.Divisions{IDs: []int32{7, 9}}, model.Divisions{All: true}

	for _, c := range []struct {
		visible model.Divisions
		chosen  int32
		all     bool
		ids     []int32
	}{
		{all, 0, true, nil}, {all, 5, false, []int32{5}},
		{own, 0, false, []int32{7, 9}}, {own, 9, false, []int32{9}}, {own, 5, false, nil},
		{model.Divisions{}, 0, false, nil}, {model.Divisions{}, 5, false, nil},
	} {
		if got := (Policy{Divisions: c.visible}).Division(c.chosen); got.All != c.all || !slices.Equal(got.IDs, c.ids) {
			t.Errorf("видны %+v, выбрано %d: %+v", c.visible, c.chosen, got)
		}
	}
}
