package model

import (
	"time"

	"github.com/guregu/null/v6"
	"github.com/jackc/pgx/v5/pgtype"
)

// Row — одна проводка листа ДДС в том виде, в каком она ложится в таблицу data.
//
// Значения справочников хранятся здесь именами, а не id: резолвом в FK занимается
// репозиторий, парсеру Google Sheets про идентификаторы знать незачем.
//
// Все поля, которые ложатся в колонки data, — null-типы, потому что пустая
// ячейка означает NULL, а не ноль и не пустую строку: debet/credit
// взаимоисключающие, как и sum_revenue/sum_cost/sum_return, а пустой текст
// в TEXT-колонке заставил бы читающий код искать и NULL, и ”.
//
// Имена справочников — исключение и остаются обычными string: в data они не
// попадают вовсе, репозиторий меняет их на id, а пустое имя там и так означает
// NULL во внешнем ключе.
type Row struct {
	Date         null.Time
	NumOper      null.String
	TypeOper     null.String
	DebetVal     null.Float
	CreditVal    null.Float
	ExRate       null.Float
	Debet        null.Float
	Credit       null.Float
	Sender       null.String
	Description  null.String
	Bank         null.String
	Period       null.Time
	Organization null.String

	Division string
	Item     string
	SubItem  string
	FinType  string
	Vid      string

	Comment1 null.String
	Comment2 null.String

	SumDash    null.Float
	SumRevenue null.Float
	SumCost    null.Float
	SumReturn  null.Float
}

// Snapshot — версия среза данных.
type Snapshot struct {
	ID      int64
	TakenAt null.Time
	// RowCount заполняется в конце заливки, поэтому у недописанного среза он NULL.
	RowCount null.Int
	Year     int
	Month    int
	Week     int
}

// ReportRow — строка сводной таблицы: один разрез подразделение → статья →
// подстатья с итогами по дебету и кредиту.
//
// Разрезы приходят строками, а не id: отчёт их только печатает, а искать по
// ним нечего. Пустое значение справочника уже заменено прочерком в запросе.
//
// Суммы — pgtype.Numeric, а не null.Float, в отличие от Row: там числа приехали
// из листа через float64 и точнее уже не станут, а здесь их посчитал Postgres
// точной десятичной арифметикой, и переводить результат в двоичную дробь ради
// печати значило бы вносить погрешность на ровном месте.
type ReportRow struct {
	Division string
	Item     string
	SubItem  string
	Debet    pgtype.Numeric
	Credit   pgtype.Numeric
}

// ClosedReportsSettings — настройка отчёта из таблицы settings (ключ closed_reports).
type ClosedReportsSettings struct {
	// ExcludedItems — статьи, не попадающие в сводку: внутреннее движение
	// денег, которое иначе задваивает итоги.
	ExcludedItems []string `json:"excluded_items"`
}

// AuthSettings — настройки входа на сайт из таблицы settings (ключ auth).
// Нулевое или отсутствующее поле значит «не задано»: допустимость значений и
// значения по умолчанию определяет auth, в базе проверок нет.
type AuthSettings struct {
	// SessionTTLDays — скользящий срок сессии, дней.
	SessionTTLDays int `json:"session_ttl_days"`
	// LoginMaxFailures — неудачных входов подряд, после которых вход запирается.
	LoginMaxFailures int `json:"login_max_failures"`
	// LoginWindowMinutes — окно подсчёта неудач и срок запрета, минут.
	LoginWindowMinutes int `json:"login_window_minutes"`
	// MinPasswordLength — минимальная длина пароля.
	MinPasswordLength int `json:"min_password_length"`
}

// PnlSettings — настройки колонок ОПиУ из таблицы settings (ключ pnl).
type PnlSettings struct {
	// DefaultMonths — сколько месяцев показывать, когда колонки не выбраны.
	DefaultMonths int `json:"default_months"`
	// MaxColumns — потолок колонок одного отчёта.
	MaxColumns int `json:"max_columns"`
}

// PeriodSettings — правило закрытия периодов из таблицы settings (ключ periods).
type PeriodSettings struct {
	// ClosingDays — дней после конца периода, пока за него ещё вносят проводки.
	// nil — не задано; 0 допустим: период закрыт сразу, как кончился.
	ClosingDays *int `json:"closing_days"`
}

// ClosedReport — готовый отчёт по закрытому периоду.
type ClosedReport struct {
	Title string
	// Snapshot — версия среза, по которой отчёт фактически посчитан.
	Snapshot Snapshot
	// Stale — использован не новейший срез: последняя загрузка оказалась
	// пустой. Читатель должен об этом знать: молча показанные вчерашние
	// данные выглядят как исправные сегодняшние.
	Stale bool
	// Limited — часть данных скрыта границей доступа читателя: итог тогда не
	// по всей компании, и сказать об этом надо в самом отчёте.
	Limited     bool
	Rows        []ReportRow
	TotalDebet  pgtype.Numeric
	TotalCredit pgtype.Numeric
}

// User — пользователь сайта и бота (таблица users).
//
// Хеша пароля здесь нет намеренно: структура уходит в ответы API и в логи,
// и хеш, оказавшийся в ней, рано или поздно уехал бы наружу. Его отдаёт
// только метод входа репозитория, отдельным значением.
type User struct {
	ID         int64
	Login      null.String
	TelegramID null.Int
	Username   null.String
	Role       string
	// Divisions — подразделения руководителя отдела, по имени; у остальных пусто.
	Divisions   []Ref
	IsAdmin     bool
	HasPassword bool
	BlockedAt   null.Time
	// LastSeenAt — последний запрос на сайте по любой из сессий.
	LastSeenAt null.Time
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// UserInput — изменяемые поля пользователя: то, что заводит и правит
// администратор. Пароль задаётся отдельно.
type UserInput struct {
	Login       null.String
	TelegramID  null.Int
	Username    null.String
	Role        string
	DivisionIDs []int32
	IsAdmin     bool
	Blocked     bool
}

// APIToken — токен стороннего сервиса (таблица api_tokens). Самого токена
// здесь нет: он показывается один раз при выпуске, в базе только хеш.
type APIToken struct {
	ID   int64
	Name string
	// UserID и UserName — чьими правами действует токен; имя — логин, а без
	// него имя пользователя или Telegram-id.
	UserID     int64
	UserName   string
	CreatedBy  null.Int
	CreatedAt  time.Time
	ExpiresAt  null.Time
	LastUsedAt null.Time
	RevokedAt  null.Time
}

// Ref — значение справочника: id и имя.
type Ref struct {
	ID   int32
	Name string
}

// TransactionScope — граница доступа к проводкам: что читателю можно видеть
// независимо от выбранных им отборов.
type TransactionScope struct {
	// ItemIDs — видимые статьи; пусто — ни одной.
	ItemIDs []int32
	// NoItem — видны и проводки без статьи.
	NoItem    bool
	Divisions Divisions
}

// Divisions — граница по подразделениям. Нулевое значение — ни одного: забытая
// или потерянная граница закрывает данные, а не открывает всю компанию.
type Divisions struct {
	// All — видны все, и проводки без подразделения тоже; IDs тогда не важны.
	All bool
	IDs []int32
}

// TransactionFilter — отборы читателя. Пустой список — без отбора, 0 в списке —
// проводки, где значение не заполнено.
type TransactionFilter struct {
	// From, To — полуинтервал учётных периодов.
	From, To    time.Time
	ItemIDs     []int32
	SubItemIDs  []int32
	DivisionIDs []int32
	// Gaps — только проводки без даты, периода или подразделения, в том числе те,
	// которых без периода нет ни в отчёте, ни в обычной выдаче. Сумма не важна:
	// нулевая и пустая допустимы.
	Gaps bool
}

// TransactionsTotal — итог по всем проводкам под отборами, а не по странице.
type TransactionsTotal struct {
	Count   int64
	SumDash string
}

// TransactionKey — место в порядке выдачи проводок (период, а при пропуске —
// дата, затем id).
type TransactionKey struct {
	Period time.Time
	ID     int64
}

// Transaction — проводка среза для чтения.
//
// Суммы — десятичные строки, как их печатает Postgres: их только показывают,
// а перевод в float64 терял бы точность. У Ref с ID = 0 ячейка пустая.
type Transaction struct {
	ID                                      int64
	Key                                     TransactionKey
	Period                                  null.Time
	Date                                    null.Time
	NumOper, TypeOper                       null.String
	DebetVal, CreditVal, ExRate             null.String
	Debet, Credit                           null.String
	Sender, Description, Bank               null.String
	Organization                            null.String
	Division, Item, SubItem, FinType, Vid   Ref
	Comment1, Comment2                      null.String
	SumDash, SumRevenue, SumCost, SumReturn null.String
}

// Analytics — сочетание аналитики, встречающееся в проводках среза.
type Analytics struct {
	Item, SubItem, Division Ref
}
