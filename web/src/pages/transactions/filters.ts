// Отборы страницы в адресе: ?from=2026-01&to=2026-03&item=3,5&sub_item=&division=&gaps=1&snapshot=.
// Месяцы — включительно, как их выбирает человек; в запрос уходит полуинтервал дат.
import type { Dictionaries } from '@/api'

import type { TransactionQuery } from './queries'

export interface Filters {
  /** Месяцы «ГГГГ-ММ», оба включительно. */
  from: string
  to: string
  item: number[]
  sub_item: number[]
  division: number[]
  /** «Только кривые данные»; в адресе — gaps=1. */
  gaps?: true
  snapshot?: number
}

/** Незаполненное значение справочника — id 0, как в API. */
export const BLANK = 0

const MONTH = /^\d{4}-(0[1-9]|1[0-2])$/

/** Без периода в адресе — текущий месяц. Испорченная часть адреса отбрасывается. */
export function parseFilters(params: URLSearchParams, today: string): Filters {
  const month = (name: string) => MONTH.exec(params.get(name) ?? '')?.[0]
  const from = month('from') ?? month('to') ?? today.slice(0, 7)
  const to = month('to') ?? from
  return {
    from,
    to: to < from ? from : to,
    item: ids(params.get('item')),
    sub_item: ids(params.get('sub_item')),
    division: ids(params.get('division')),
    gaps: params.get('gaps') ? true : undefined,
    snapshot: Number(params.get('snapshot')) || undefined,
  }
}

function ids(raw: string | null): number[] {
  return raw ? raw.split(',').filter((v) => /^\d+$/.test(v)).map(Number) : []
}

export function toQuery(f: Filters): TransactionQuery {
  const list = (v: number[]) => (v.length > 0 ? v : undefined)
  return {
    from: `${f.from}-01`,
    to: `${nextMonth(f.to)}-01`,
    snapshot: f.snapshot,
    item: list(f.item),
    sub_item: list(f.sub_item),
    division: list(f.division),
    gaps: f.gaps,
  }
}

function nextMonth(key: string): string {
  const year = Number(key.slice(0, 4))
  const month = Number(key.slice(5))
  return month === 12 ? `${year + 1}-01` : `${year}-${String(month + 1).padStart(2, '0')}`
}

/** Подстатьи выбранных статей, без выбора — все. Одна подстатья может стоять под несколькими статьями. */
export function subItemsOf(d: Dictionaries, items: number[]): { id: number; name: string }[] {
  const shown = items.length > 0 ? d.items.filter((i) => items.includes(i.id)) : d.items
  const byId = new Map(shown.flatMap((i) => i.sub_items).map((s) => [s.id, s]))
  return [...byId.values()].sort((a, b) => a.name.localeCompare(b.name, 'ru'))
}
