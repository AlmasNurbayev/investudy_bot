import { formatMoney } from '@/money'
import { DEFAULT_COLUMNS } from '@/pages/transactions/columns'
import { useTransactions, type TransactionQuery } from '@/pages/transactions/queries'
import { TransactionsTable } from '@/pages/transactions/TransactionsTable'
import { Button, Loading } from '@/ui/Button'
import { ErrorAlert } from '@/ui/Card'
import { Modal } from '@/ui/overlays'

/** Одна сумма отчёта: что это за ячейка и каким отбором получить её проводки. */
export interface Cell {
  /** Путь до строки: раздел, подразделение, подстатья. */
  path: string[]
  period: string
  amount: string
  /** Период и срез — показанного отчёта: проводки обязаны сойтись с ячейкой и после новой загрузки. */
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
        {data && <span className="ui-muted"> · проводок: {(data.pages[0]?.total?.count ?? rows.length).toLocaleString('ru-RU')}{hasNextPage && `, показаны первые ${rows.length}`}</span>}
      </p>
      {isPending && <Loading />}
      {data && rows.length === 0 && <p className="ui-table__empty">Проводок за этот период нет</p>}
      {rows.length > 0 && <TransactionsTable rows={rows} columns={columnsFor(cell.query)} />}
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

/** Разрез, по которому раскрыта ячейка, одинаков у всех строк и уже стоит в заголовке окна. */
function columnsFor({ division, sub_item }: TransactionQuery): string[] {
  return [...DEFAULT_COLUMNS, 'comment1'].filter((id) => !(id === 'division' && division) && !(id === 'sub_item' && sub_item))
}
