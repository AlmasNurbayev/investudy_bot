// Package access — политика доступа к ОПиУ: кому какие строки и подразделения.
//
// Одна функция на сайт и бота: вторая копия границы разошлась бы с первой
// молча, а цена расхождения — финансовые данные не тому читателю.
package access

import (
	"errors"
	"fmt"
	"slices"

	"investudy_bot/internal/model"
)

// Role — роль пользователя (колонка users.role).
type Role string

const (
	DivisionHead Role = "division_head"
	COO          Role = "coo"
	CCO          Role = "cco"
	Founder      Role = "founder"
	CFO          Role = "cfo"
)

// lastLine — последняя видимая строка ОПиУ, включительно; "" — все.
//
// Константа, а не таблица: это логика, а не данные. Код строки, а не sort:
// sort правится в админке при вставке строк, а код у итога постоянный.
// Сравнение по порядку строк делает движок (pnl.Structure.Visible), и если
// кода в структуре не окажется, он вернёт ошибку, а не весь отчёт.
var lastLine = map[Role]string{
	DivisionHead: "1", // валовая прибыль
	COO:          "4", // операционная
	CCO:          "6", // чистая
	Founder:      "",
	CFO:          "",
}

// Boundary — роль с границей и её последняя видимая строка.
type Boundary struct {
	Role     Role
	LastLine string
}

// Boundaries — роли, видящие не весь отчёт, от самой узкой. По ним правка структуры
// узнаёт, какие строки трогать нельзя и у кого изменится доступ.
func Boundaries() []Boundary {
	out := []Boundary{}
	for _, r := range []Role{DivisionHead, COO, CCO} {
		out = append(out, Boundary{Role: r, LastLine: lastLine[r]})
	}

	return out
}

// Valid — роль из списка. Таблица users роль не проверяет (в базе нет
// логики), поэтому проверка при сохранении — здесь же, рядом со списком.
func Valid(r Role) bool {
	_, ok := lastLine[r]
	return ok
}

// User — то, что политике нужно знать о пользователе.
type User struct {
	Role Role
	// DivisionIDs — подразделения руководителя отдела; у остальных ролей не важны.
	DivisionIDs []int32
	IsAdmin     bool
}

// Policy — что пользователю можно видеть.
type Policy struct {
	// LastLine — код последней видимой строки ОПиУ, включительно; "" — все.
	LastLine string
	// Divisions — видимые подразделения. Фильтр
	// накладывается в запросе до агрегации: чужие суммы не должны попасть
	// ни в строки, ни в итоги, ни в раскрытие.
	Divisions model.Divisions
	// ShowUnmapped — видеть неразмеченные статьи и проводки без статьи:
	// администратору, потому что чинить разметку ему, и тем, кто видит все
	// данные. Остальным достаточно знать, что отчёт неполон.
	ShowUnmapped bool
	// AllData — видны все проводки, и исключённые из ОПиУ тоже (переводы,
	// займы). Учредитель и финдир; is_admin этого не даёт — он не про глубину.
	AllData bool
}

// Division — по каким подразделениям читать данные, если читатель выбрал id
// (0 — без выбора). Выбор границу не расширяет: чужое id не даёт ни одного.
func (p Policy) Division(id int32) model.Divisions {
	switch {
	case id == 0:
		return p.Divisions
	case p.Divisions.All || slices.Contains(p.Divisions.IDs, id):
		return model.Divisions{IDs: []int32{id}}
	}

	return model.Divisions{}
}

// ErrNoDivision — руководитель отдела без подразделения.
var ErrNoDivision = errors.New("руководителю отдела не назначено подразделение")

// For считает политику пользователя.
//
// Неизвестная роль и руководитель без подразделения — ошибки, а не «всё»
// и не «ничего молча»: база это уже запрещает проверками, и если такое
// всё же пришло, отчёт показывать нельзя.
func For(u User) (Policy, error) {
	last, ok := lastLine[u.Role]
	if !ok {
		return Policy{}, fmt.Errorf("неизвестная роль %q", u.Role)
	}

	// Нет последней строки — нет и границы: видно всё, а не только разделы ОПиУ.
	all := last == ""
	p := Policy{LastLine: last, Divisions: model.Divisions{All: true}, ShowUnmapped: u.IsAdmin || all, AllData: all}

	if u.Role == DivisionHead {
		if len(u.DivisionIDs) == 0 {
			return Policy{}, ErrNoDivision
		}

		p.Divisions = model.Divisions{IDs: u.DivisionIDs}
	}

	return p, nil
}

// ForUser — политика пользователя из таблицы users: одна на сайт и бота.
func ForUser(u model.User) (Policy, error) {
	ids := make([]int32, len(u.Divisions))
	for i, d := range u.Divisions {
		ids[i] = d.ID
	}

	return For(User{Role: Role(u.Role), DivisionIDs: ids, IsAdmin: u.IsAdmin})
}

// Full — видно всё. Для TELEGRAM_ADMIN_ID: у него может не быть строки в
// users, а значит, и роли.
func Full() Policy {
	return Policy{Divisions: model.Divisions{All: true}, ShowUnmapped: true, AllData: true}
}
