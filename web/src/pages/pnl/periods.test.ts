import { expect, it } from 'vitest'

import { isUnfinished, lastPeriods, parseColumns, periodsOfYear, periodTitle, resize, yearChoices } from './periods'

it('разбирает ключи одной длины, остальное отвергает', () => {
  expect(parseColumns(['2026-03', '2025-12'])).toEqual({ grain: 'month', keys: ['2026-03', '2025-12'] })
  expect(parseColumns(['2026-q1'])).toEqual({ grain: 'quarter', keys: ['2026-Q1'] })
  expect(parseColumns(['2026'])?.grain).toBe('year')
  for (const bad of [[], [''], ['2026-13'], ['2026-3'], ['2026-Q5'], ['2026-03', '2026-Q1'], ['2026-03', '2026-03']]) {
    expect(parseColumns(bad)).toBeNull()
  }
})

it('последние периоды: текущий год — по текущий, прошлый — по конец', () => {
  expect(lastPeriods('month', 2026, 3, '2026-02-10')).toEqual(['2025-12', '2026-01', '2026-02'])
  expect(lastPeriods('month', 2025, 2, '2026-02-10')).toEqual(['2025-11', '2025-12'])
  expect(lastPeriods('quarter', 2026, 4, '2026-08-31')).toEqual(['2025-Q4', '2026-Q1', '2026-Q2', '2026-Q3'])
  expect(lastPeriods('year', 2026, 2, '2026-08-31')).toEqual(['2025', '2026'])
})

it('число колонок меняется слева и не даёт повторов', () => {
  const columns = { grain: 'month' as const, keys: ['2026-02', '2025-12', '2026-03'] }
  expect(resize(columns, 2)).toEqual(['2025-12', '2026-03'])
  expect(resize(columns, 5)).toEqual(['2025-11', '2026-01', '2026-02', '2025-12', '2026-03'])
})

it('текущий и будущий периоды не закончены', () => {
  expect(isUnfinished('month', '2026-07', '2026-08-31')).toBe(false)
  expect(isUnfinished('month', '2026-08', '2026-08-31')).toBe(true)
  expect(isUnfinished('quarter', '2026-Q3', '2026-08-31')).toBe(true)
  expect(isUnfinished('year', '2025', '2026-08-31')).toBe(false)
})

it('подписи и списки', () => {
  expect(periodTitle('month', '2026-03')).toBe('Мар 2026')
  expect(periodTitle('quarter', '2026-Q4')).toBe('IV кв. 2026')
  expect(periodsOfYear('quarter', 2026)).toEqual(['2026-Q1', '2026-Q2', '2026-Q3', '2026-Q4'])
  expect(yearChoices(['2019-01'], '2026-08-31')).toEqual([2026, 2025, 2024, 2023, 2022, 2019])
})
