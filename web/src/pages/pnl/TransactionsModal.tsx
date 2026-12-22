import type { Transaction } from '@/api'
import { formatDay } from '@/format'
import { formatMoney } from '@/money'
import { Button, Loading } from '@/ui/Button'
import { ErrorAlert } from '@/ui/Card'
import { Modal } from '@/ui/overlays'

import { useTransactions, type TransactionQuery } from './queries'

/** Одна сумма отчёта: что это за ячейка и каким отбором получить её проводки. */
export interface Cell {
  /** Путь до строки: раздел, подразделение, подстатья. */
  path: string[]
  period: string
  amount: string
  query: TransactionQuery
}

/** Проводки, из которых сложилась сумма в ячейке отчёта. */
export function TransactionsModal({ cell, onClose }: { cell: Cell; onClose: () => void }) {
  const { data, error, isPending, hasNextPage, isFetchingNextPage, fetchNextPage } = useTransactions(cell.query)
  const rows = data?.pages.flatMap((p) => p.items) ?? []

  return (
    <Modal title={cell.path.join(' → ')} onClose={onClose} wide>
      <p className="pnl-cell-summary">
        {cell.period}: <strong>{formatMoney(cell.amount)}</strong>
        {data && <span className="ui-muted"> · {hasNextPage ? `показаны первые ${rows.length} проводок` : `проводок: ${rows.length}`}</span>}
      </p>
      {isPending && <Loading />}
      {data && rows.length === 0 && <p className="ui-table__empty">Проводок за этот период нет</p>}
      {rows.length > 0 && <TransactionsTable rows={rows} query={cell.query} />}
      {error && <ErrorAlert error={error} />}
      <div className="ui-actions">
        {hasNextPage && (
          <Button onPress={() => void fetchNextPage()} loading={isFetchingNextPage}>
            Показать ещё
          </Button>
        )}
        <Button variant="primary" onPress={onClose}>
          Закрыть
        </Button>
      </div>
    </Modal>
  )
}

function TransactionsTable({ rows, query }: { rows: Transaction[]; query: TransactionQuery }) {
  // Разрез, по которому раскрыта ячейка, одинаков у всех строк и уже стоит в заголовке окна.
  const showDivision = query.division === undefined
  const showSubItem = query.sub_item === undefined

  return (
    <div className="ui-table-wrap pnl-transactions">
      <table className="ui-table">
        <thead>
          <tr>
            <th>Дата</th>
            <th className="pnl-amount">Сумма</th>
            {showDivision && <th>Подразделение</th>}
            <th>Статья</th>
            {showSubItem && <th>Подстатья</th>}
            <th>Контрагент</th>
            <th>Назначение платежа</th>
            <th>Комментарий</th>
            <th>Банк, организация</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((t) => (
            <tr key={t.id}>
              <td className="pnl-nowrap">{t.date ? formatDay(t.date) : '—'}</td>
              <td className="pnl-amount">{formatMoney(t.sum_dash ?? '')}</td>
              {showDivision && <td>{t.division?.name ?? '—'}</td>}
              <td>{t.item?.name ?? '—'}</td>
              {showSubItem && <td>{t.sub_item?.name ?? '—'}</td>}
              <td className="pnl-text">{t.sender}</td>
              <td className="pnl-text">{t.description}</td>
              <td className="pnl-text">{[t.comment1, t.comment2].filter(Boolean).join('; ')}</td>
              <td>{[t.bank, t.organization].filter(Boolean).join(', ')}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}
