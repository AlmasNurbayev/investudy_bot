import { expect, it } from 'vitest'

import { endOfDay, formatDateTime, today } from './format'

it('показывает время в Алматы, а не в поясе браузера', () => {
  expect(formatDateTime('2026-12-31T20:30:00Z')).toBe('01.01.2027, 01:30')
})

it('сегодня — по Алматы: в 20:00 UTC там уже завтра', () => {
  expect(today(new Date('2026-12-22T20:00:00Z'))).toBe('2026-12-23')
})

it('срок «до 31-го» включает 31-е', () => {
  expect(formatDateTime(endOfDay('2026-12-31'))).toBe('31.12.2026, 23:59')
})
