import { useQuery } from '@tanstack/react-query'

import { api, unwrap, type Grain, type PnlReport } from '@/api'

export interface PnlQuery {
  grain: Grain
  /** Пусто — колонки выбирает сервер: последние месяцы по текущий. */
  cols: string[]
  snapshot?: number
  /** Id подразделения: отчёт только по нему, раскрытый до подстатей. */
  division?: number
}

export function usePnl({ grain, cols, snapshot, division }: PnlQuery) {
  return useQuery({
    queryKey: ['pnl', division ?? null, grain, cols, snapshot ?? null],
    queryFn: () => unwrap(api.GET('/api/pnl', { params: { query: { grain, cols: cols.length > 0 ? cols : undefined, snapshot, division } } })),
    // Смена колонки не гасит таблицу: прежние цифры видны, пока грузятся новые.
    // Кроме смены подразделения: чужие цифры под новым названием приняли бы за его.
    placeholderData: (previous: PnlReport | undefined, query) => (query?.queryKey[1] === (division ?? null) ? previous : undefined),
  })
}
