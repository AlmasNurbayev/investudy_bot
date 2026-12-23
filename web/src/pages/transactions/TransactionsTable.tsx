import type { Transaction } from '@/api'

import { COLUMNS, REQUIRED_COLUMNS, type Column } from './columns'

const cellClass = { amount: 'pnl-amount', day: 'pnl-nowrap', text: 'pnl-text', wide: 'pnl-text tx-wide' }

/** Проводки с выбранными колонками; порядок колонок — всегда один. */
export function TransactionsTable({ rows, columns, loading, gaps }: {
  rows: Transaction[]
  columns: readonly string[]
  loading?: boolean
  /** Показать пропуски: обязательные колонки видны всегда, пустые ячейки в них помечены. */
  gaps?: boolean
}) {
  const required = gaps ? REQUIRED_COLUMNS : []
  const shown = COLUMNS.filter((c) => columns.includes(c.id) || required.includes(c.id))

  return (
    <div className="ui-table-wrap tx-table" aria-busy={loading}>
      <table className="ui-table" aria-label="Проводки">
        <thead>
          <tr>
            {shown.map((c) => (
              <th key={c.id} className={c.kind === 'amount' ? 'pnl-amount' : undefined}>
                {c.title}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((t) => (
            <tr key={t.id}>
              {shown.map((c) => (
                <td key={c.id} className={className(c)}>
                  {/* Прочерк — только у аналитики: её отсутствие заметно в отчёте, а пустой комментарий — обычное дело. */}
                  {c.value(t) || (required.includes(c.id) ? <span className="tx-gap">не заполнено</span> : c.kind ? '' : '—')}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

function className(c: Column): string | undefined {
  return c.kind && cellClass[c.kind]
}
