import { keepPreviousData, useInfiniteQuery, useQuery } from '@tanstack/react-query'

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

export interface TransactionQuery {
  /** Период и срез — показанного отчёта: проводки обязаны сойтись с ячейкой и после новой загрузки. */
  from: string
  to: string
  snapshot: number
  /** Код строки отчёта. */
  line?: string
  /** Id справочников; 0 — значение не заполнено. */
  item?: number[]
  division?: number[]
  sub_item?: number[]
}

export function useTransactions(query: TransactionQuery) {
  return useInfiniteQuery({
    queryKey: ['transactions', query],
    queryFn: ({ pageParam }) => unwrap(api.GET('/api/transactions', { params: { query: { ...query, limit: 500, cursor: pageParam } } })),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (page) => page.next_cursor ?? undefined,
  })
}

export function useSnapshots() {
  return useQuery({ queryKey: ['snapshots'], queryFn: () => unwrap(api.GET('/api/snapshots')) })
}
