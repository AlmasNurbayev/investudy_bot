import { keepPreviousData, useQuery } from '@tanstack/react-query'

import { api, unwrap, type Grain } from '@/api'

export interface PnlQuery {
  grain: Grain
  /** Пусто — колонки выбирает сервер: последние месяцы по текущий. */
  cols: string[]
  snapshot?: number
}

export function usePnl({ grain, cols, snapshot }: PnlQuery) {
  return useQuery({
    queryKey: ['pnl', grain, cols, snapshot ?? null],
    queryFn: () => unwrap(api.GET('/api/pnl', { params: { query: { grain, cols: cols.length > 0 ? cols : undefined, snapshot } } })),
    // Смена колонки не гасит таблицу: прежние цифры видны, пока грузятся новые.
    placeholderData: keepPreviousData,
  })
}

export function useSnapshots() {
  return useQuery({ queryKey: ['snapshots'], queryFn: () => unwrap(api.GET('/api/snapshots')) })
}
