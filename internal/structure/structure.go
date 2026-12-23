// Package structure — правка структуры ОПиУ из админки: строк отчёта и разметки статей.
//
// Ошибка здесь меняет цифры у всех, а перенос строки — ещё и то, что видит каждая роль.
// Поэтому правка сначала показывается (Preview), а сохраняется только поверх той
// структуры, которую человек видел (Version).
package structure

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"

	"investudy_bot/internal/access"
	"investudy_bot/internal/lib/money"
	"investudy_bot/internal/lib/snapshot"
	"investudy_bot/internal/pnl"
	"investudy_bot/internal/report"
)

// ErrChanged — пока человек правил, структуру изменил кто-то другой. Записать поверх
// значило бы молча отменить его правку.
var ErrChanged = errors.New("структуру изменил другой администратор")

// ValidationError — правка отвергнута; Problems — по пункту на нарушение.
type ValidationError struct {
	Problems []string
}

func (e ValidationError) Error() string {
	return "неверная структура ОПиУ: " + strings.Join(e.Problems, "; ")
}

// Reader — структура и справочник статей (реализует repository.Reader).
type Reader interface {
	PnlStructure(ctx context.Context) (pnl.Structure, error)
	Items(ctx context.Context) ([]pnl.Ref, error)
}

// Store — запись (реализует repository.Users).
type Store interface {
	UpdatePnlStructure(ctx context.Context, change func(current pnl.Structure) (pnl.Structure, error)) error
}

// Reports — расчёт цифр по двум структурам (реализует report.Service).
type Reports interface {
	ComparePnl(ctx context.Context, policy access.Policy, before, after pnl.Structure, now time.Time) (report.Comparison, error)
}

type Service struct {
	reader  Reader
	store   Store
	reports Reports
}

func New(reader Reader, store Store, reports Reports) *Service {
	return &Service{reader: reader, store: store, reports: reports}
}

// Item — статья и её место. Section — код раздела; пусто — исключена (Excluded) либо не
// размечена.
type Item struct {
	Name     string
	Section  string
	Excluded bool
}

// View — структура для формы.
type View struct {
	Version string
	Lines   []pnl.Line
	// Items — справочник и размеченные заранее статьи, проводок по которым ещё нет.
	Items []Item
	// Locked — номера строк, на которые опираются доступ, дашборд и страница «Подразделение».
	Locked []string
}

// Draft — новая структура целиком. Порядок Lines — порядок строк отчёта; ID = 0 — новая
// строка. Статьи, которой нет в Items, — неразмеченная.
type Draft struct {
	Version string
	Lines   []pnl.Line
	Items   []Item
}

// Preview — что изменит правка.
type Preview struct {
	Years []int
	Lines []LineChange
	// Unmapped — суммы статей вне разметки до и после.
	Unmapped [2][]pgtype.Numeric
	Access   []AccessChange
	// NoFigures — цифр нет: у администратора нет роли с отчётом или ничего не загружено.
	NoFigures bool
	// Limited — цифры только до границы доступа администратора.
	Limited bool
}

// LineChange — строка до и после. Пустая сумма (Valid = false) — строки с этой стороны нет.
type LineChange struct {
	Code, Title    string
	Kind           pnl.Kind
	Added, Removed bool
	Before, After  []pgtype.Numeric
}

// AccessChange — статьи, которые роль начнёт или перестанет видеть.
type AccessChange struct {
	Role           access.Role
	Opened, Closed []string
}

func (s *Service) Get(ctx context.Context) (View, error) {
	current, err := s.reader.PnlStructure(ctx)
	if err != nil {
		return View{}, err
	}

	refs, err := s.reader.Items(ctx)
	if err != nil {
		return View{}, err
	}

	codes := make(map[int32]string, len(current.Lines))
	for _, l := range current.Lines {
		codes[l.ID] = l.Code
	}

	items := map[string]Item{}
	for _, ref := range refs {
		if name := pnl.NormalizeItem(ref.Name); name != "" {
			items[name] = Item{Name: name}
		}
	}

	for name, line := range current.Items {
		it := Item{Name: pnl.NormalizeItem(name), Excluded: line == nil}
		if line != nil {
			it.Section = codes[*line]
		}

		items[it.Name] = it
	}

	list := make([]Item, 0, len(items))
	for _, it := range items {
		list = append(list, it)
	}
	slices.SortFunc(list, func(a, b Item) int { return cmp.Compare(a.Name, b.Name) })

	return View{Version: current.Version(), Lines: current.Lines, Items: list, Locked: locked()}, nil
}

// Preview считает отчёт по нынешней и новой структуре, ничего не записывая. policy —
// граница самого администратора: админка глубину отчёта не даёт. nil — роли с отчётом нет.
func (s *Service) Preview(ctx context.Context, policy *access.Policy, d Draft, now time.Time) (Preview, error) {
	before, err := s.reader.PnlStructure(ctx)
	if err != nil {
		return Preview{}, err
	}

	after, err := apply(before, d)
	if err != nil {
		return Preview{}, err
	}

	out := Preview{}
	if out.Access, err = accessChanges(before, after); err != nil {
		return Preview{}, err
	}

	if policy == nil {
		out.NoFigures = true
		return out, nil
	}

	cmpr, err := s.reports.ComparePnl(ctx, *policy, before, after, now)
	if errors.Is(err, snapshot.ErrNoSnapshot) {
		out.NoFigures = true
		return out, nil
	}
	if err != nil {
		return Preview{}, err
	}

	out.Years = cmpr.Years
	out.Limited = !policy.AllData
	out.Lines = lineChanges(before, after, cmpr)
	out.Unmapped = [2][]pgtype.Numeric{
		sumUnmapped(cmpr.Before.Unmapped, len(cmpr.Years)), sumUnmapped(cmpr.After.Unmapped, len(cmpr.Years)),
	}

	return out, nil
}

// Save записывает структуру целиком. Проверка идёт внутри транзакции, под блокировкой
// таблицы: два сохранения разом иначе оба сочли бы свою версию свежей. before — прежняя
// структура: истории в базе нет.
func (s *Service) Save(ctx context.Context, d Draft) (view View, before pnl.Structure, err error) {
	err = s.store.UpdatePnlStructure(ctx, func(current pnl.Structure) (pnl.Structure, error) {
		before = current
		return apply(current, d)
	})
	if err != nil {
		return View{}, pnl.Structure{}, err
	}

	view, err = s.Get(ctx)

	return view, before, err
}

// Номер: «7» или «7.1». Он стоит в адресе расшифровки и в отчёте, поэтому без букв и пробелов.
var codeRe = regexp.MustCompile(`^[1-9]\d?(\.[1-9]\d?)?$`)

const maxTitle = 100

// apply проверяет правку и строит по ней структуру. У новых строк временные
// отрицательные id: настоящие раздаст база.
func apply(current pnl.Structure, d Draft) (pnl.Structure, error) {
	if d.Version != current.Version() {
		return pnl.Structure{}, ErrChanged
	}

	var problems []string
	fail := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }

	old := make(map[int32]pnl.Line, len(current.Lines))
	for _, l := range current.Lines {
		old[l.ID] = l
	}

	out := pnl.Structure{Items: make(map[string]*int32, len(d.Items))}
	byCode := make(map[string]pnl.Line, len(d.Lines))
	seen := make(map[int32]bool, len(d.Lines))

	for i, l := range d.Lines {
		l.Code, l.Title, l.Sort = strings.TrimSpace(l.Code), strings.TrimSpace(l.Title), (i+1)*10

		was, exists := old[l.ID]
		switch {
		case l.ID == 0:
			l.ID = -int32(i + 1)
		case !exists || seen[l.ID]:
			fail("Строка %d: такой строки в структуре нет", i+1)
		case was.Kind != l.Kind:
			fail("Строка %s: раздел нельзя превратить в итог и наоборот, заведите новую", was.Code)
		}
		seen[l.ID] = true

		if !codeRe.MatchString(l.Code) {
			fail("Строка %d: номер — одно или два числа через точку, например 7 или 7.1", i+1)
		} else if _, dup := byCode[l.Code]; dup {
			fail("Номер %s стоит у двух строк", l.Code)
		}
		byCode[l.Code] = l

		if n := utf8.RuneCountInString(l.Title); n == 0 || n > maxTitle {
			fail("Строка %s: название — от 1 до %d символов", cmp.Or(l.Code, fmt.Sprint(i+1)), maxTitle)
		}

		out.Lines = append(out.Lines, l)
	}

	// Защищён именно тот раздел, а не номер: иначе «1» можно было бы отдать другой строке.
	for _, l := range current.Lines {
		if slices.Contains(locked(), l.Code) && byCode[l.Code].ID != l.ID {
			fail("Строку %s «%s» нельзя удалить или сменить ей номер: на неё опираются доступ ролей, дашборд или страница «Подразделение»", l.Code, l.Title)
		}
	}

	for _, it := range d.Items {
		name := pnl.NormalizeItem(it.Name)
		if _, dup := out.Items[name]; dup || name == "" {
			fail("Статья «%s» указана дважды или без имени", name)
			continue
		}

		if it.Excluded {
			out.Items[name] = nil
			continue
		}

		line, ok := byCode[it.Section]
		if !ok || line.Kind != pnl.Section {
			fail("Статья «%s»: раздела %s нет", name, it.Section)
			continue
		}

		out.Items[name] = &line.ID
	}

	// Общая с расчётом проверка — последней: здесь остаётся то, чего форма прислать не может.
	if len(problems) == 0 {
		if err := out.Validate(); err != nil {
			fail("%s", err)
		}
	}

	if len(problems) > 0 {
		return pnl.Structure{}, ValidationError{Problems: problems}
	}

	return out, nil
}

// locked — номера строк, которые знает код: границы ролей, ряды дашборда и расходы
// диаграммы подразделения.
func locked() []string {
	codes := append(report.DashboardLines(), report.ExpenseLines()...)
	for _, b := range access.Boundaries() {
		codes = append(codes, b.LastLine)
	}
	slices.Sort(codes)

	return slices.Compact(codes)
}

// accessChanges сравнивает статьи, видимые каждой роли с границей. Правка разметки двигает
// и доступ к проводкам: раздел, поднятый над валовой прибылью, увидит руководитель отдела.
func accessChanges(before, after pnl.Structure) ([]AccessChange, error) {
	var out []AccessChange

	for _, b := range access.Boundaries() {
		was, err := before.VisibleNames(b.LastLine)
		if err != nil {
			return nil, err
		}

		now, err := after.VisibleNames(b.LastLine)
		if err != nil {
			return nil, err
		}

		c := AccessChange{Role: b.Role, Opened: except(now, was), Closed: except(was, now)}
		if len(c.Opened)+len(c.Closed) > 0 {
			out = append(out, c)
		}
	}

	return out, nil
}

func except(a, b []string) []string {
	out := []string{}
	for _, v := range a {
		if !slices.Contains(b, v) {
			out = append(out, v)
		}
	}

	return out
}

// lineChanges сводит два отчёта построчно: в порядке нового, удалённые — в конце.
func lineChanges(before, after pnl.Structure, c report.Comparison) []LineChange {
	has := func(s pnl.Structure, id int32) bool {
		return slices.ContainsFunc(s.Lines, func(l pnl.Line) bool { return l.ID == id })
	}
	values := func(r pnl.Report, id int32) []pgtype.Numeric {
		for _, l := range r.Lines {
			if l.ID == id {
				return l.Values
			}
		}

		return make([]pgtype.Numeric, len(c.Years))
	}

	var out []LineChange
	add := func(l pnl.LineValues) {
		out = append(out, LineChange{
			Code: l.Code, Title: l.Title, Kind: l.Kind, Added: !has(before, l.ID), Removed: !has(after, l.ID),
			Before: values(c.Before, l.ID), After: values(c.After, l.ID),
		})
	}

	for _, l := range c.After.Lines {
		add(l)
	}
	for _, l := range c.Before.Lines {
		if !slices.ContainsFunc(c.After.Lines, func(a pnl.LineValues) bool { return a.ID == l.ID }) {
			add(l)
		}
	}

	return out
}

func sumUnmapped(list []pnl.Unmapped, cols int) []pgtype.Numeric {
	out := make([]pgtype.Numeric, cols)
	for i := range out {
		out[i] = money.Sum(nil)
		for _, u := range list {
			out[i] = money.Add(out[i], u.Values[i])
		}
	}

	return out
}
