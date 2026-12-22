import type { Token } from '@/api'

type TokenStatus = 'active' | 'expired' | 'revoked'

/** Отзыв важнее срока: отозванный токен остаётся отозванным и после истечения. */
export function tokenStatus(token: Pick<Token, 'revoked_at' | 'expires_at'>, now: Date): TokenStatus {
  if (token.revoked_at) return 'revoked'
  if (token.expires_at && new Date(token.expires_at) <= now) return 'expired'
  return 'active'
}
