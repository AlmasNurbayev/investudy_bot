import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import { api, ApiError, unwrap, type Me, type User, type UserCreate, type UserUpdate } from '@/api'
import { forget, meKey } from '@/session'

const fetchUsers = () => unwrap(api.GET('/api/admin/users'))

export function useUsers() {
  return useQuery({ queryKey: ['admin', 'users'], queryFn: fetchUsers })
}

export function useDivisions() {
  return useQuery({ queryKey: ['admin', 'divisions'], queryFn: () => unwrap(api.GET('/api/admin/divisions')) })
}

export function useCreateUser() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (body: UserCreate) => unwrap(api.POST('/api/admin/users', { body })),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['admin'] }),
  })
}

/**
 * Меняет только названные поля. API принимает пользователя целиком, поэтому остальные берутся
 * из свежего списка, а не с экрана: правка роли по устаревшей странице иначе молча сняла бы
 * блокировку, которую за это время поставил другой администратор.
 */
export function useUpdateUser(me: Me) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async ({ id, changes }: { id: number; changes: Partial<UserUpdate> }) => {
      const user = (await fetchUsers()).find((u) => u.id === id)
      if (!user) throw new ApiError(404, { message: 'Пользователь не найден' })
      return unwrap(api.PUT('/api/admin/users/{id}', { params: { path: { id } }, body: { ...toUpdate(user), ...changes } }))
    },
    onSuccess: (user) => {
      // Своя роль или логин — профиль в шапке и на главной тоже устарел.
      if (user.id === me.id) void qc.invalidateQueries({ queryKey: meKey })
    },
    // Весь раздел: блокировка отзывает и токены пользователя.
    onSettled: () => qc.invalidateQueries({ queryKey: ['admin'] }),
  })
}

export function useSetPassword(me: Me) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, password }: { id: number; password: string }) =>
      unwrap(api.PUT('/api/admin/users/{id}/password', { params: { path: { id } }, body: { password } })),
    // Пароль в переменных запроса не должен пережить окно.
    gcTime: 0,
    onSuccess: async (_, { id }) => {
      // Смена пароля гасит все сессии пользователя: своя — тоже, дальше только вход.
      if (id === me.id) forget(qc)
      else await qc.invalidateQueries({ queryKey: ['admin'] })
    },
  })
}

function toUpdate(u: User): UserUpdate {
  return {
    login: u.login ?? null,
    telegram_id: u.telegram_id ?? null,
    username: u.username ?? null,
    role: u.role,
    division_ids: u.divisions.map((d) => d.id),
    is_admin: u.is_admin,
    blocked: !!u.blocked_at,
  }
}

/** То же правило, что у имени владельца токена в API: логин, иначе имя, иначе Telegram-id. */
export function userName(u: User): string {
  return u.login ?? u.username ?? `Telegram ${u.telegram_id}`
}
