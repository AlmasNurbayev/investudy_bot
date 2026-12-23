// API-клиент на TS-типах из api/openapi.yaml. Типы: make generate → schema.d.ts; файл не
// правится руками, актуальность проверяет CI (npm run check:api).
import createClient from 'openapi-fetch'

import type { components, paths } from './schema'

type Schemas = components['schemas']
export type Me = Schemas['Me']
export type Role = Schemas['Role']
export type User = Schemas['User']
export type UserCreate = Schemas['UserCreate']
export type UserUpdate = Schemas['UserUpdate']
export type Token = Schemas['Token']
export type TokenCreate = Schemas['TokenCreate']
export type TokenIssued = Schemas['TokenIssued']
export type Grain = Schemas['Grain']
export type PnlReport = Schemas['PnlReport']
export type PnlLine = Schemas['PnlLine']
export type PnlNode = Schemas['PnlNode']
export type PnlExpenses = Schemas['PnlExpenses']
export type Ref = Schemas['Ref']
export type Dashboard = Schemas['Dashboard']
export type DashboardYear = Schemas['DashboardYear']
export type DashboardSeries = Schemas['DashboardSeries']
export type PnlStructure = Schemas['PnlStructure']
export type PnlStructureLine = Schemas['PnlStructureLine']
export type PnlStructureDraft = Schemas['PnlStructureDraft']
export type PnlStructurePreview = Schemas['PnlStructurePreview']
export type PnlLineChange = Schemas['PnlLineChange']
export type Settings = Schemas['Settings']
export type SettingsPatch = Schemas['SettingsPatch']
export type Transaction = Schemas['Transaction']
export type TransactionField = Schemas['TransactionField']
export type Dictionaries = Schemas['Dictionaries']

export const api = createClient<paths>({
  // Абсолютный адрес того же origin: Request вне браузера (тесты) не принимает относительный.
  baseUrl: globalThis.location?.origin ?? '',
  credentials: 'same-origin',
  // Списки в контракте — через запятую (explode: false), а клиент по умолчанию повторяет параметр.
  querySerializer: { array: { style: 'form', explode: false } },
  // fetch берётся в момент запроса, а не при создании клиента — так его можно подменить в тестах.
  fetch: (req) => globalThis.fetch(req),
})

/**
 * Ошибка API. Тексты для пользователя приходят с сервера ({ message, problems }) и второй раз
 * на фронте не пишутся. status 0 — ответа не было вовсе.
 */
export class ApiError extends Error {
  readonly status: number
  /** Нарушения проверки, по одному на пункт. */
  readonly problems: readonly string[]

  constructor(status: number, body?: Partial<Schemas['Error']>) {
    super(body?.message || fallbackMessage(status))
    this.name = 'ApiError'
    this.status = status
    this.problems = body?.problems ?? []
  }
}

/** Текст для ответов без тела от API: например, 502 от nginx, пока API перезапускается. */
function fallbackMessage(status: number): string {
  if (status === 0) return 'Нет связи с сервером'
  if (status >= 500) return 'Сервер временно недоступен, попробуйте ещё раз'
  return `Запрос не выполнен (HTTP ${status})`
}

type FetchResult<T> = { data?: T; error?: unknown; response: Response }

/** Возвращает данные или бросает ApiError — для TanStack Query. */
export async function unwrap<T>(request: Promise<FetchResult<T>>): Promise<T> {
  let res: FetchResult<T>
  try {
    res = await request
  } catch {
    throw new ApiError(0)
  }
  if (!res.response.ok) {
    // Тело не от API (страница ошибки nginx) приходит строкой, а не объектом.
    const body = typeof res.error === 'object' && res.error !== null ? res.error : undefined
    throw new ApiError(res.response.status, body)
  }
  return res.data as T
}

export function errorText(err: unknown): string {
  return err instanceof ApiError ? err.message : 'Что-то пошло не так, обновите страницу'
}

/** Ошибка одной строкой, вместе с нарушениями проверки, — для всплывающих уведомлений. */
export function errorLine(err: unknown): string {
  const problems = err instanceof ApiError ? err.problems : []
  return [errorText(err), problems.join('; ')].filter(Boolean).join(': ')
}
