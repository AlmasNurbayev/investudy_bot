import { expect, it } from 'vitest'

import { formatMoney, formatMoneyShort, growth, isZero, shares } from './money'

const plain = (s: string) => s.replaceAll('\u00a0', ' ')

it('разряды и копейки, без потери точности на больших суммах', () => {
  expect(plain(formatMoney('-1234567.89'))).toBe('−1 234 567,89')
  expect(plain(formatMoney('999999999999999.99'))).toBe('999 999 999 999 999,99')
  expect(formatMoney('')).toBe('—')
})

it('округление до тенге', () => {
  const cases = { '1234.49': '1 234', '1234.50': '1 235', '-999.50': '−1 000', '-0.49': '0', '0.00': '0', '100': '100', '': '—' }
  for (const [value, want] of Object.entries(cases)) expect(plain(formatMoneyShort(value))).toBe(want)
})

it('ноль — это ноль, а не пусто', () => {
  expect(['0.00', '-0.00', '0'].map(isZero)).toEqual([true, true, true])
  expect(['', '0.01', '10.00'].map(isZero)).toEqual([false, false, false])
})

it('рост к прошлому году', () => {
  expect(growth('112.40', '100.00')).toBe('+12\u00a0%')
  expect(growth('87.50', '100.00')).toBe('−13\u00a0%')
  expect(growth('100.10', '100.00')).toBe('0\u00a0%')
  expect(growth('0.00', '100.00')).toBe('−100\u00a0%')
  expect(growth('5.00', '0.00')).toBeNull()
  expect(growth('-5.00', '10.00')).toBeNull()
  expect(growth('5.00', '-10.00')).toBeNull()
})

it('доли: десятые процента, убыток и ноль — без доли', () => {
  const parts = (v: string[]) => shares(v).map((s) => s && plain(s))
  expect(parts(['200.00', '100.00'])).toEqual(['66,7 %', '33,3 %'])
  expect(parts(['50.00', '-10.00', '0.00'])).toEqual(['100,0 %', null, null])
  expect(parts(['-1.00'])).toEqual([null])
  expect(parts([])).toEqual([])
})
