// Текущий пользователь и выход. Сессия — в httpOnly cookie, фронтенд о её токене не знает.
import { MutationCache, QueryCache, QueryClient, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import { api, ApiError, unwrap, type Me } from '@/api'

export const meKey = ['me'] as const

/** null — не вошёл. */
export function useMe() {
  return useQuery({
    queryKey: meKey,
    queryFn: async (): Promise<Me | null> => {
      try {
        return await unwrap(api.GET('/api/me'))
      } catch (err) {
        if (err instanceof ApiError && err.status === 401) return null
        throw err
      }
    },
    staleTime: 60_000,
  })
}

/**
 * Убирает из кеша всё, что видел прошлый пользователь: у следующего другая граница доступа.
 * Профиль обнуляется, а не удаляется: на него подписано приложение, и после удаления подписка
 * осталась бы на старом запросе — экран входа не показался бы.
 */
export function forget(qc: QueryClient) {
  qc.setQueryData(meKey, null)
  qc.removeQueries({ predicate: (q) => q.queryKey[0] !== meKey[0] })
}

export function useLogout() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => unwrap(api.POST('/api/auth/logout')),
    // Только при успехе: иначе экран входа показался бы при живой cookie, и человек за чужим
    // компьютером решил бы, что вышел. 401 (сессии уже нет) обрабатывает createQueryClient.
    onSuccess: () => forget(qc),
  })
}

/** Сессию отозвали (блокировка, смена пароля) — любой запрос вернёт 401, и приложение покажет вход. */
export function createQueryClient(): QueryClient {
  const onError = (err: unknown) => {
    if (err instanceof ApiError && err.status === 401) forget(client)
  }
  const client: QueryClient = new QueryClient({
    queryCache: new QueryCache({ onError }),
    mutationCache: new MutationCache({ onError }),
    defaultOptions: {
      queries: {
        // 4xx повтором не лечится.
        retry: (count, err) => !(err instanceof ApiError && err.status >= 400 && err.status < 500) && count < 2,
        refetchOnWindowFocus: false,
      },
    },
  })
  return client
}
