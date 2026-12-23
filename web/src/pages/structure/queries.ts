import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import { api, unwrap, type PnlStructureDraft } from '@/api'
import { toast } from '@/ui/toast'

const structureKey = ['admin', 'pnl-structure'] as const

export function useStructure() {
  // Без фонового обновления: под открытой правкой структура не должна меняться сама. Чужую
  // правку ловит сервер по version.
  return useQuery({ queryKey: structureKey, queryFn: () => unwrap(api.GET('/api/admin/pnl-structure')), staleTime: Infinity, gcTime: 0 })
}

export function usePreview() {
  return useMutation({ mutationFn: (body: PnlStructureDraft) => unwrap(api.POST('/api/admin/pnl-structure/preview', { body })) })
}

export function useSaveStructure() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (body: PnlStructureDraft) => unwrap(api.PUT('/api/admin/pnl-structure', { body })),
    onSuccess: (saved) => {
      // Здесь, а не у кнопки: с новой структурой редактор открывается заново, и кнопки уже нет.
      toast.success('Структура сохранена')
      qc.setQueryData(structureKey, saved)
      // Отчёт, дашборд и проводки построены по прежней структуре.
      void qc.invalidateQueries({ predicate: (q) => q.queryKey[0] !== 'admin' })
    },
  })
}
