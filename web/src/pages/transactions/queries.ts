import { keepPreviousData, useInfiniteQuery, useQuery } from '@tanstack/react-query'

import { api, unwrap } from '@/api'

export interface TransactionQuery {
  /** Полуинтервал учётных периодов, «ГГГГ-ММ-ДД». */
  from: string
  to: string
  /** Нет — последний срез. */
  snapshot?: number
  /** Код строки отчёта. */
  line?: string
  /** Id справочников; 0 — значение не заполнено. */
  item?: number[]
  division?: number[]
  sub_item?: number[]
  /** Только проводки без даты, периода или подразделения. */
  gaps?: true
}

export function useTransactions(query: TransactionQuery) {
  return useInfiniteQuery({
    queryKey: ['transactions', query],
    queryFn: ({ pageParam }) => unwrap(api.GET('/api/transactions', { params: { query: { ...query, limit: 500, cursor: pageParam } } })),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (page) => page.next_cursor ?? undefined,
    // Смена отбора не гасит таблицу: прежние строки видны, пока грузятся новые.
    placeholderData: keepPreviousData,
  })
}

/** line — только значения из проводок этой строки отчёта. */
export function useDictionaries(snapshot?: number, line?: string) {
  return useQuery({
    queryKey: ['dictionaries', snapshot ?? null, line ?? null],
    queryFn: () => unwrap(api.GET('/api/dictionaries', { params: { query: { snapshot, line } } })),
    placeholderData: keepPreviousData,
  })
}
