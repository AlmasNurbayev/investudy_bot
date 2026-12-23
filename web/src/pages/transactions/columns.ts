// Колонки таблицы проводок. Названия — как в листе ДДС, где там не двусмысленно («Тип» там два).
// Файл выгрузки собирает сервер, со своим списком: internal/export/columns.go. Менять вместе.
import type { Transaction, TransactionField } from '@/api'
import { formatDay } from '@/format'
import { formatMoney } from '@/money'

export interface Column {
  id: TransactionField
  title: string
  kind?: 'amount' | 'day' | 'text' | 'wide'
  value: (t: Transaction) => string | null | undefined
}

const money = (v: string | null | undefined) => (v ? formatMoney(v) : '')

export const COLUMNS: readonly Column[] = [
  { id: 'date', title: 'Дата', kind: 'day', value: (t) => t.date && formatDay(t.date) },
  { id: 'period', title: 'Период', kind: 'day', value: (t) => t.period && formatDay(t.period) },
  { id: 'sum_dash', title: 'Сумма', kind: 'amount', value: (t) => money(t.sum_dash) },
  { id: 'division', title: 'Подразделение', value: (t) => t.division?.name },
  { id: 'item', title: 'Статья', value: (t) => t.item?.name },
  { id: 'sub_item', title: 'Подстатья', value: (t) => t.sub_item?.name },
  { id: 'sender', title: 'Контрагент', kind: 'text', value: (t) => t.sender },
  { id: 'description', title: 'Назначение платежа', kind: 'wide', value: (t) => t.description },
  { id: 'comment2', title: 'Комментарий', kind: 'text', value: (t) => t.comment2 },
  { id: 'bank', title: 'Банк', value: (t) => t.bank },
  { id: 'organization', title: 'Организация', value: (t) => t.organization },
  { id: 'num_oper', title: 'Номер операции', value: (t) => t.num_oper },
  { id: 'type_oper', title: 'Тип операции', value: (t) => t.type_oper },
  { id: 'fin_type', title: 'Доход или расход', value: (t) => t.fin_type?.name },
  { id: 'vid', title: 'Вид', value: (t) => t.vid?.name },
  { id: 'debet', title: 'Дебет', kind: 'amount', value: (t) => money(t.debet) },
  { id: 'credit', title: 'Кредит', kind: 'amount', value: (t) => money(t.credit) },
  { id: 'debet_val', title: 'Дебет, валюта', kind: 'amount', value: (t) => money(t.debet_val) },
  { id: 'credit_val', title: 'Кредит, валюта', kind: 'amount', value: (t) => money(t.credit_val) },
  // Курс — до восьми знаков, хвост из нулей ничего не говорит.
  { id: 'ex_rate', title: 'Курс', kind: 'amount', value: (t) => t.ex_rate?.replace(/\.?0+$/, '').replace('.', ',') },
  { id: 'sum_revenue', title: 'Сумма дохода', kind: 'amount', value: (t) => money(t.sum_revenue) },
  { id: 'sum_cost', title: 'Сумма расхода', kind: 'amount', value: (t) => money(t.sum_cost) },
  { id: 'sum_return', title: 'Сумма возврата', kind: 'amount', value: (t) => money(t.sum_return) },
  // Заполнен у одной проводки из ста, поэтому последний.
  { id: 'comment1', title: 'Учёт', kind: 'text', value: (t) => t.comment1 },
]

export const DEFAULT_COLUMNS: readonly TransactionField[] = [
  'date', 'sum_dash', 'division', 'item', 'sub_item', 'sender', 'description', 'comment2', 'bank', 'organization',
]

/** Без этих значений проводка — «кривая»: тот же набор, что у отбора gaps в API. */
export const REQUIRED_COLUMNS: readonly TransactionField[] = ['date', 'period', 'division']

const STORAGE_KEY = 'transactions.columns'

/** Выбранные колонки, а при отборе пропусков — и те, где пропуски ищут. Порядок всегда один. */
export function shownColumns(ids: readonly string[], gaps?: boolean): Column[] {
  return COLUMNS.filter((c) => ids.includes(c.id) || (gaps && REQUIRED_COLUMNS.includes(c.id)))
}

/** Набор колонок — привычка человека, а не часть отчёта: хранится в браузере, а не в адресе. */
export function loadColumns(): string[] {
  try {
    const saved: unknown = JSON.parse(localStorage.getItem(STORAGE_KEY) ?? 'null')
    // Колонку могли убрать в новой версии сайта.
    const known = Array.isArray(saved) ? COLUMNS.filter((c) => saved.includes(c.id)).map((c) => c.id) : []
    if (known.length > 0) return known
  } catch {
    // Хранилище закрыто настройками браузера или испорчено — остаётся набор по умолчанию.
  }
  return [...DEFAULT_COLUMNS]
}

export function saveColumns(ids: string[]) {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(ids))
  } catch {
    // Не сохранилось — выбор действует до ухода со страницы.
  }
}
