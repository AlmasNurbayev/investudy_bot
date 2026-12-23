import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import { api, unwrap, type SettingsPatch } from '@/api'

const settingsKey = ['admin', 'settings'] as const

export function useSettings() {
  return useQuery({ queryKey: settingsKey, queryFn: () => unwrap(api.GET('/api/admin/settings')) })
}

/** Сервер меняет только присланный раздел, поэтому шлётся один блок страницы, а не все. */
export function useUpdateSettings() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (body: SettingsPatch) => unwrap(api.PATCH('/api/admin/settings', { body })),
    onSuccess: (saved) => {
      qc.setQueryData(settingsKey, saved)
      // Срок закрытия и колонки меняют и отчёт, и дашборд: открытые раньше страницы устарели.
      void qc.invalidateQueries({ predicate: (q) => q.queryKey[0] !== 'admin' })
    },
  })
}
