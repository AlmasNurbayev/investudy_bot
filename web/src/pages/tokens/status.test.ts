import { expect, it } from 'vitest'

import { tokenStatus } from './status'

const now = new Date('2026-12-22T10:00:00Z')

it.each([
  [{}, 'active'],
  [{ expires_at: null, revoked_at: null }, 'active'],
  [{ expires_at: '2026-12-22T10:00:01Z' }, 'active'],
  [{ expires_at: '2026-12-22T10:00:00Z' }, 'expired'],
  [{ expires_at: '2026-01-01T00:00:00Z', revoked_at: '2025-12-01T00:00:00Z' }, 'revoked'],
] as const)('%o → %s', (token, want) => {
  expect(tokenStatus(token, now)).toBe(want)
})
