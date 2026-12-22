import { expect, it } from 'vitest'

import { chosenYears, yearsParam } from './years'

const years = (...loaded: number[]) => [2024, 2025, 2026].map((year) => ({ year, has_data: loaded.includes(year) }))

it('годы из адреса, а без них — два последних с данными', () => {
  const all = years(2024, 2025, 2026)
  expect(chosenYears(all, null)).toEqual([2025, 2026])
  expect(chosenYears(all, '2026,2024')).toEqual([2024, 2026])
  expect(chosenYears(all, '2019,мусор')).toEqual([2025, 2026])
  // Начало января: за новый год проводок ещё нет.
  expect(chosenYears(years(2024, 2025), null)).toEqual([2024, 2025])
  expect(chosenYears(years(), null)).toEqual([2026])
})

it('выбор по умолчанию в адрес не пишется', () => {
  const all = years(2024, 2025, 2026)
  expect(yearsParam(all, [2026, 2025])).toBeNull()
  expect(yearsParam(all, [2026, 2024])).toBe('2024,2026')
})
