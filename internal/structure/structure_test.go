package structure

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"investudy_bot/internal/access"
	"investudy_bot/internal/lib/money"
	"investudy_bot/internal/lib/snapshot"
	"investudy_bot/internal/pnl"
	"investudy_bot/internal/report"
)

func id(v int32) *int32 { return &v }

// current — урезанный сид: все защищённые строки и по разделу под каждым итогом.
func current() pnl.Structure {
	return pnl.Structure{
		Lines: []pnl.Line{
			{ID: 1, Code: "1.1", Title: "Выручка", Kind: pnl.Section, Sort: 10, Expand: []pnl.Dim{pnl.ByDivision}},
			{ID: 2, Code: "1.2", Title: "Возвраты", Kind: pnl.Section, Sort: 20},
			{ID: 3, Code: "1", Title: "Валовая", Kind: pnl.Total, Sort: 30},
			{ID: 4, Code: "2", Title: "Админ", Kind: pnl.Section, Sort: 40},
			{ID: 5, Code: "4", Title: "Операционная", Kind: pnl.Total, Sort: 50},
			{ID: 6, Code: "5", Title: "Прочие", Kind: pnl.Section, Sort: 60},
			{ID: 7, Code: "6", Title: "Чистая", Kind: pnl.Total, Sort: 70},
		},
		Items: map[string]*int32{"доходы": id(1), "админ": id(4), "прочее": id(6), "перевод": nil},
	}
}

// stub — чтение, запись и расчёт: считает настоящим движком по двум годам.
type stub struct {
	facts []pnl.Fact
	err   error
	saved *pnl.Structure
}

func (s *stub) PnlStructure(context.Context) (pnl.Structure, error) { return current(), nil }

func (s *stub) Items(context.Context) ([]pnl.Ref, error) {
	return []pnl.Ref{{ID: 1, Name: "Доходы"}, {ID: 2, Name: "новая"}, {ID: 3, Name: ""}}, nil
}

func (s *stub) UpdatePnlStructure(_ context.Context, change func(pnl.Structure) (pnl.Structure, error)) error {
	next, err := change(current())
	if err == nil {
		s.saved = &next
	}

	return err
}

func (s *stub) ComparePnl(_ context.Context, p access.Policy, before, after pnl.Structure, now time.Time) (report.Comparison, error) {
	if s.err != nil {
		return report.Comparison{}, s.err
	}

	out := report.Comparison{Years: []int{now.Year() - 1, now.Year()}}

	var err error
	if out.Before, err = pnl.Build(before, 2, s.facts, p.LastLine); err != nil {
		return out, err
	}
	out.After, err = pnl.Build(after, 2, s.facts, p.LastLine)

	return out, err
}

func newService() (*Service, *stub) {
	st := &stub{}
	return New(st, st, st), st
}

// draftOf — правка без изменений: с неё начинает каждый случай.
func draftOf(t *testing.T, svc *Service) Draft {
	t.Helper()

	v, err := svc.Get(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	d := Draft{Version: v.Version, Lines: v.Lines}
	for _, it := range v.Items {
		if it.Excluded || it.Section != "" {
			d.Items = append(d.Items, it)
		}
	}

	return d
}

func TestGet(t *testing.T) {
	svc, _ := newService()

	v, err := svc.Get(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	// «админ», «перевод», «прочее» размечены заранее — в справочнике их ещё нет.
	want := []Item{{"админ", "2", false}, {"доходы", "1.1", false}, {"новая", "", false}, {"перевод", "", true}, {"прочее", "5", false}}
	if !reflect.DeepEqual(v.Items, want) {
		t.Errorf("статьи %+v, ждали %+v", v.Items, want)
	}
	if got := strings.Join(v.Locked, " "); got != "1 1.1 1.2 1.3 4 6" {
		t.Errorf("защищены %s", got)
	}
}

// Правка без изменений даёт ту же структуру: порядок и статьи не плывут.
func TestApplyNothing(t *testing.T) {
	svc, _ := newService()

	got, err := apply(current(), draftOf(t, svc))
	if err != nil || got.Version() != current().Version() {
		t.Errorf("%+v %v", got, err)
	}
}

func TestApplyProblems(t *testing.T) {
	svc, _ := newService()

	for name, c := range map[string]struct {
		edit func(*Draft)
		want string
	}{
		"удалена граница роли":      {func(d *Draft) { d.Lines = append(d.Lines[:2:2], d.Lines[3:]...) }, "Строку 1 «Валовая» нельзя удалить"},
		"номер дашборда сменён":     {func(d *Draft) { d.Lines[1].Code = "1.9" }, "Строку 1.2 «Возвраты» нельзя"},
		"граница отдана другой":     {func(d *Draft) { d.Lines[2].Code, d.Lines[4].Code = "4", "1" }, "Строку 1 «Валовая» нельзя"},
		"раздел стал итогом":        {func(d *Draft) { d.Lines[3].Kind, d.Items = pnl.Total, nil }, "раздел нельзя превратить"},
		"два одинаковых номера":     {func(d *Draft) { d.Lines[3].Code = "5" }, "Номер 5 стоит у двух строк"},
		"номер с буквой":            {func(d *Draft) { d.Lines[3].Code = "2а" }, "Строка 4: номер"},
		"пустое название":           {func(d *Draft) { d.Lines[3].Title = "  " }, "Строка 2: название"},
		"чужая строка":              {func(d *Draft) { d.Lines[3].ID = 99 }, "Строка 4: такой строки"},
		"строка дважды":             {func(d *Draft) { d.Lines[3].ID = 6 }, "такой строки"},
		"статья у итога":            {func(d *Draft) { d.Items[0].Section = "4" }, "раздела 4 нет"},
		"статья удалённого раздела": {func(d *Draft) { d.Lines = append(d.Lines[:3:3], d.Lines[4:]...) }, "Статья «админ»: раздела 2 нет"},
		"статья дважды":             {func(d *Draft) { d.Items = append(d.Items, Item{Name: " Доходы", Excluded: true}) }, "указана дважды"},
		"неизвестный разрез":        {func(d *Draft) { d.Lines[3].Expand = []pnl.Dim{"bank"} }, "неизвестный разрез"},
		"раскрытие у нового итога": {func(d *Draft) {
			d.Lines = append(d.Lines, pnl.Line{Code: "8", Title: "Итог", Kind: pnl.Total, Expand: []pnl.Dim{pnl.ByDivision}})
		}, "у итога не бывает"},
		"неизвестный тип новой": {func(d *Draft) { d.Lines = append(d.Lines, pnl.Line{Code: "8", Title: "Итог", Kind: "sum"}) }, "неизвестный тип"},
	} {
		d := draftOf(t, svc)
		c.edit(&d)

		_, err := apply(current(), d)
		var invalid ValidationError
		if !errors.As(err, &invalid) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, ждали «%s»", name, err, c.want)
		}
	}

	d := draftOf(t, svc)
	d.Version = "старая"
	if _, err := apply(current(), d); !errors.Is(err, ErrChanged) {
		t.Errorf("устаревшая версия: %v", err)
	}
}

func fact(t *testing.T, col int, item, sum string) pnl.Fact {
	t.Helper()

	var n pgtype.Numeric
	if err := n.Scan(sum); err != nil {
		t.Fatal(err)
	}

	return pnl.Fact{Col: col, Item: item, Sum: n}
}

func TestPreview(t *testing.T) {
	svc, st := newService()
	st.facts = []pnl.Fact{fact(t, 1, "доходы", "100"), fact(t, 1, "админ", "-30"), fact(t, 0, "новая", "7")}
	now := time.Date(2026, time.December, 23, 0, 0, 0, 0, time.UTC)

	// «Админ» поднят над валовой, «Прочие» удалены, «новая» — в новом разделе в конце.
	d := draftOf(t, svc)
	admin := d.Lines[3]
	d.Lines = []pnl.Line{d.Lines[0], d.Lines[1], admin, d.Lines[2], d.Lines[4], d.Lines[6], {Code: "7", Title: "Новый", Kind: pnl.Section}}
	d.Items = []Item{{Name: "доходы", Section: "1.1"}, {Name: "админ", Section: "2"}, {Name: "перевод", Excluded: true}, {Name: "новая", Section: "7"}}

	show := func(p Preview) string {
		var out []string
		for _, l := range p.Lines {
			mark := map[bool]string{true: "+"}[l.Added] + map[bool]string{true: "-"}[l.Removed]
			out = append(out, fmt.Sprintf("%s%s %s→%s", mark, l.Code, money.Decimal(l.Before[1]), money.Decimal(l.After[1])))
		}

		return strings.Join(out, " | ")
	}

	full := access.Full()
	p, err := svc.Preview(context.Background(), &full, d, now)
	if err != nil {
		t.Fatal(err)
	}
	want := "1.1 100.00→100.00 | 1.2 0.00→0.00 | 2 -30.00→-30.00 | 1 100.00→70.00 | 4 70.00→70.00 | 6 70.00→70.00 | +7 →0.00 | -5 0.00→"
	if got := show(p); got != want {
		t.Errorf("строки:\n%s\nждали\n%s", got, want)
	}
	if b, a := money.Decimal(p.Unmapped[0][0]), money.Decimal(p.Unmapped[1][0]); b != "7.00" || a != "0.00" {
		t.Errorf("неразмеченные %s → %s", b, a)
	}

	wantAccess := []AccessChange{
		{access.DivisionHead, []string{"админ"}, []string{}},
		{access.CCO, []string{}, []string{"прочее"}},
	}
	if !reflect.DeepEqual(p.Access, wantAccess) || p.Limited || p.NoFigures {
		t.Errorf("доступ %+v, limited=%v, без цифр=%v", p.Access, p.Limited, p.NoFigures)
	}

	// Администратор с узкой ролью ниже своей границы сумм не видит.
	p, err = svc.Preview(context.Background(), &access.Policy{LastLine: "1", ShowUnmapped: true}, d, now)
	if got := show(p); err != nil || got != "1.1 100.00→100.00 | 1.2 0.00→0.00 | 2 →-30.00 | 1 100.00→70.00" || !p.Limited {
		t.Errorf("с границей: %s %v", got, err)
	}

	// Нет роли или данных — доступ показан, цифр нет.
	if p, err = svc.Preview(context.Background(), nil, d, now); err != nil || !p.NoFigures || len(p.Access) != 2 {
		t.Errorf("без роли: %+v %v", p, err)
	}
	st.err = snapshot.ErrNoSnapshot
	if p, err = svc.Preview(context.Background(), &full, d, now); err != nil || !p.NoFigures {
		t.Errorf("без данных: %+v %v", p, err)
	}
	if st.saved != nil {
		t.Error("предпросмотр записал структуру")
	}
}
