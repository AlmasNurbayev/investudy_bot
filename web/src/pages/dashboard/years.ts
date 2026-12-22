import type { Dashboard, DashboardYear } from '@/api'

const defaultCount = 2

/** По умолчанию — два последних года, за которые есть данные. */
export function defaultYears(years: DashboardYear[]): number[] {
  const loaded = years.filter((y) => y.has_data).map((y) => y.year)
  // Данных нет вовсе — показывается хотя бы текущий год.
  return loaded.length > 0 ? loaded.slice(-defaultCount) : years.slice(-1).map((y) => y.year)
}

/** Годы из адреса («2025,2026»), от старого к новому. Незагруженные и чужие отбрасываются: ссылка могла устареть. */
export function chosenYears(years: DashboardYear[], param: string | null): number[] {
  const asked = param?.split(',') ?? []
  const chosen = years.filter((y) => y.has_data && asked.includes(String(y.year))).map((y) => y.year)
  return chosen.length > 0 ? chosen : defaultYears(years)
}

/** Адрес для выбора; null — выбор по умолчанию, такая ссылка и через год покажет свежие годы. */
export function yearsParam(years: DashboardYear[], chosen: number[]): string | null {
  const value = chosen.toSorted((a, b) => a - b).join(',')
  return value === defaultYears(years).join(',') ? null : value
}

/** Дашборд только с выбранными годами. */
export function pickYears(data: Dashboard, chosen: number[]): Dashboard {
  const keep = (y: { year: number }) => chosen.includes(y.year)
  return { ...data, years: data.years.filter(keep), series: data.series.map((s) => ({ ...s, years: s.years.filter(keep) })) }
}
