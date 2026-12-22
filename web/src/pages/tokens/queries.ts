import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import { api, unwrap, type TokenCreate, type User } from '@/api'

const tokensKey = ['admin', 'tokens'] as const

export function useTokens() {
  return useQuery({ queryKey: tokensKey, queryFn: () => unwrap(api.GET('/api/admin/tokens')) })
}

export function useUsers() {
  return useQuery({ queryKey: ['admin', 'users'], queryFn: () => unwrap(api.GET('/api/admin/users')) })
}

export function useIssueToken() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (body: TokenCreate) => unwrap(api.POST('/api/admin/tokens', { body })),
    // Ответ несёт сам токен: после закрытия окна он не должен оставаться в кеше запросов.
    gcTime: 0,
    onSuccess: () => qc.invalidateQueries({ queryKey: tokensKey }),
  })
}

export function useRevokeToken() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: number) => unwrap(api.DELETE('/api/admin/tokens/{id}', { params: { path: { id } } })),
    // И при ошибке тоже: 404 значит, что список на экране устарел.
    onSettled: () => qc.invalidateQueries({ queryKey: tokensKey }),
  })
}

/** То же правило, что у имени владельца токена в API: логин, иначе имя, иначе Telegram-id. */
export function userName(u: User): string {
  return u.login ?? u.username ?? `Telegram ${u.telegram_id}`
}
