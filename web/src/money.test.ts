import { expect, it } from 'vitest'

import { formatMoney, formatMoneyShort, isZero } from './money'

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
