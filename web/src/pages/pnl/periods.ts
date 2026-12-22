// Колонки отчёта: ключи те же, что в API и в адресе страницы, — «2026-03», «2026-Q1», «2026».
// Для счёта «на период раньше» ключ переводится в порядковый номер периода.
import type { Grain } from '@/api'

const PER_YEAR: Record<Grain, number> = { month: 12, quarter: 4, year: 1 }
const MONTHS = ['Янв', 'Фев', 'Мар', 'Апр', 'Май', 'Июн', 'Июл', 'Авг', 'Сен', 'Окт', 'Ноя', 'Дек']
const QUARTERS = ['I', 'II', 'III', 'IV']

const FORMATS: [Grain, RegExp][] = [
  ['month', /^(\d{4})-(0[1-9]|1[0-2])$/],
  ['quarter', /^(\d{4})-Q([1-4])$/],
  ['year', /^(\d{4})$/],
]

/** Выбранные колонки: одной длины и без повторов. */
export interface Columns {
  grain: Grain
  keys: string[]
}

/** null — ключи с ошибкой, разной длины или с повтором: такой запрос отвергнет и API. */
export function parseColumns(raw: readonly string[]): Columns | null {
  const keys = raw.map((k) => k.trim().toUpperCase())
  const grain = grainOf(keys[0] ?? '')
  if (!grain || new Set(keys).size !== keys.length || keys.some((k) => grainOf(k) !== grain)) return null
  return { grain, keys }
}

function grainOf(key: string): Grain | undefined {
  return FORMATS.find(([, re]) => re.test(key))?.[0]
}

function toIndex(grain: Grain, key: string): number {
  const part = grain === 'year' ? 1 : Number(key.slice(grain === 'month' ? 5 : 6))
  return yearOf(key) * PER_YEAR[grain] + part - 1
}

function toKey(grain: Grain, index: number): string {
  const year = Math.floor(index / PER_YEAR[grain])
  const part = (index % PER_YEAR[grain]) + 1
  if (grain === 'month') return `${year}-${String(part).padStart(2, '0')}`
  return grain === 'quarter' ? `${year}-Q${part}` : String(year)
}

export function yearOf(key: string): number {
  return Number(key.slice(0, 4))
}

export function periodTitle(grain: Grain, key: string): string {
  if (grain === 'year') return key
  const part = Number(key.slice(grain === 'month' ? 5 : 6)) - 1
  return grain === 'month' ? `${MONTHS[part]} ${yearOf(key)}` : `${QUARTERS[part]} кв. ${yearOf(key)}`
}

/** Период, в который попадает день «ГГГГ-ММ-ДД». */
function currentIndex(grain: Grain, today: string): number {
  const month = Number(today.slice(5, 7)) - 1
  return yearOf(today) * PER_YEAR[grain] + Math.floor((month * PER_YEAR[grain]) / 12)
}

/** Период ещё идёт или не начался: с полными его напрямую не сравнить. */
export function isUnfinished(grain: Grain, key: string, today: string): boolean {
  return toIndex(grain, key) >= currentIndex(grain, today)
}

/** Последние count периодов года: у текущего — по текущий период, у прошлых — по декабрь. */
export function lastPeriods(grain: Grain, year: number, count: number, today: string): string[] {
  const last = Math.min((year + 1) * PER_YEAR[grain] - 1, year === yearOf(today) ? currentIndex(grain, today) : Infinity)
  return Array.from({ length: count }, (_, i) => toKey(grain, last - count + 1 + i))
}

/** Меняет число колонок слева: правые, самые свежие, остаются как были. */
export function resize({ grain, keys }: Columns, count: number): string[] {
  const out = keys.slice(-count)
  for (let i = toIndex(grain, out[0]!) - 1; out.length < count; i--) {
    const key = toKey(grain, i)
    // Колонки выбирают в любом порядке, и предыдущий период уже может стоять правее.
    if (!out.includes(key)) out.unshift(key)
  }
  return out
}

/** Годы для выбора: последние пять и те, что уже стоят в колонках (отчёт мог прийти ссылкой). */
export function yearChoices(keys: readonly string[], today: string): number[] {
  const now = yearOf(today)
  return [...new Set([...Array.from({ length: 5 }, (_, i) => now - i), ...keys.map(yearOf)])].sort((a, b) => b - a)
}

export function periodsOfYear(grain: Grain, year: number): string[] {
  return Array.from({ length: PER_YEAR[grain] }, (_, i) => toKey(grain, year * PER_YEAR[grain] + i))
}
