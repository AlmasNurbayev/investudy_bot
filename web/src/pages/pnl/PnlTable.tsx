import { useLayoutEffect, useRef, useState, type KeyboardEvent, type ReactNode } from 'react'

import type { PnlLine, PnlNode, PnlReport, Ref } from '@/api'
import { formatMoney, formatMoneyShort, isZero } from '@/money'
import type { TransactionQuery } from '@/pages/transactions/queries'
import { Button } from '@/ui/Button'
import { Select } from '@/ui/Select'

import { periodsOfYear, periodTitle, yearChoices, type Columns } from './periods'
import { TransactionsModal, type Cell } from './TransactionsModal'

interface Row {
  /** Путь до строки: по нему она остаётся раскрытой при смене колонок и среза. */
  id: string
  name: string
  /** Названия от раздела до этой строки. */
  path: string[]
  /** Отбор проводок, из которых сложилась строка. */
  filter: Filter
  values: string[]
  children: Row[]
}

type Filter = Pick<TransactionQuery, 'line' | 'item' | 'division' | 'sub_item'>

export function PnlTable({ division, report, columns, today, loading, onColumnsChange }: {
  /** Отчёт одного подразделения: строки раскрыты сразу, проводки ячеек — только его. */
  division?: Ref
  report: PnlReport
  columns: Columns
  today: string
  loading: boolean
  onColumnsChange: (keys: string[]) => void
}) {
  // Строки, которые читатель переключил сам; остальные — как принято у страницы.
  const [toggled, setToggled] = useState<ReadonlySet<string>>(new Set())
  const startOpen = division !== undefined
  const isRowOpen = (id: string) => toggled.has(id) !== startOpen
  const [cell, setCell] = useState<Cell | null>(null)

  // Свежие периоды справа: если все не влезли, видны должны быть они. Смена одной колонки
  // таблицу не двигает — человек смотрит на неё.
  const wrap = useRef<HTMLDivElement>(null)
  const shape = `${columns.grain} × ${columns.keys.length}`
  const scrolledFor = useRef('')
  useLayoutEffect(() => {
    if (!wrap.current || scrolledFor.current === shape) return
    scrolledFor.current = shape
    wrap.current.scrollLeft = wrap.current.scrollWidth
  }, [shape])

  const lines = report.lines.map((line) => ({ line, row: lineRow(line, division) }))
  const expandable = lines.flatMap(({ row }) => expandableIds(row))
  const allOpen = expandable.length > 0 && expandable.every(isRowOpen)

  const toggle = (id: string) =>
    setToggled((prev) => {
      const next = new Set(prev)
      if (!next.delete(id)) next.add(id)
      return next
    })

  // Сумма ищется по ключу колонки: пока грузится новая, остальные показывают свои цифры, а не чужие.
  const positions = columns.keys.map((key) => report.columns.findIndex((c) => c.key === key))
  const cells = ({ path, filter, values }: Pick<Row, 'path' | 'filter' | 'values'>) =>
    positions.map((p, i) => {
      const key = columns.keys[i]!
      const column = report.columns[p]
      const amount = values[p]
      if (!column || amount === undefined) return <LoadingAmount key={key} />
      const { from, to } = column
      const details = { path, period: periodTitle(columns.grain, key), amount, query: { ...filter, from, to, snapshot: report.snapshot.id } }
      return <Amount key={key} value={amount} onOpen={() => setCell(details)} />
    })

  const renderRows = (row: Row, level: number, code?: string, total?: boolean): ReactNode[] => {
    const isOpen = isRowOpen(row.id)
    return [
      <tr key={row.id} className={`pnl-row pnl-row--${level}${total ? ' pnl-row--total' : ''}`}>
        <th scope="row">
          <span className="pnl-name">
            {row.children.length > 0 ? (
              <button type="button" className="pnl-toggle" aria-expanded={isOpen} onClick={() => toggle(row.id)}>
                <span className="pnl-toggle__icon" aria-hidden="true" />
                <RowName code={code} name={row.name} />
              </button>
            ) : (
              <span className="pnl-leaf">
                <RowName code={code} name={row.name} />
              </span>
            )}
          </span>
        </th>
        {cells(row)}
      </tr>,
      ...(isOpen ? row.children.flatMap((child) => renderRows(child, level + 1)) : []),
    ]
  }

  const unmapped = report.unmapped ?? []

  return (
    <div ref={wrap} className="ui-table-wrap pnl-wrap" aria-busy={loading}>
      <table className="ui-table pnl-table">
        <thead>
          <tr>
            <th scope="col">
              {expandable.length > 0 && (
                <Button size="sm" onPress={() => setToggled(new Set(allOpen === startOpen ? expandable : []))}>
                  {allOpen ? 'Свернуть всё' : 'Раскрыть всё'}
                </Button>
              )}
            </th>
            {columns.keys.map((key, i) => (
              <th key={key} scope="col">
                <ColumnSelect columns={columns} position={i} today={today} onChange={onColumnsChange} />
                {report.columns[positions[i]!]?.closed === false && <div className="pnl-open">не закрыт</div>}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>{lines.flatMap(({ line, row }) => renderRows(row, 0, line.code, line.kind === 'total'))}</tbody>
        {unmapped.length > 0 && (
          <tbody>
            <tr className="pnl-row pnl-row--caption">
              <th scope="rowgroup" colSpan={columns.keys.length + 1}>
                <span className="pnl-name">Не отнесены к строкам отчёта</span>
              </th>
            </tr>
            {unmapped.map((u) => (
              <tr key={u.item} className="pnl-row pnl-row--1">
                <th scope="row">
                  <span className="pnl-name">{u.item || noItem}</span>
                </th>
                {cells({ ...inDivision(division, u.item || noItem, { item: u.item_ids }), values: u.values })}
              </tr>
            ))}
          </tbody>
        )}
      </table>
      {cell && <TransactionsModal cell={cell} onClose={() => setCell(null)} />}
    </div>
  )
}

function RowName({ code, name }: { code?: string; name: string }) {
  return (
    <>
      {code && <span className="pnl-code">{code}</span>}
      <span>{name}</span>
    </>
  )
}

function LoadingAmount() {
  return <td className="pnl-amount pnl-amount--zero">…</td>
}

/**
 * Сумма остаётся обычным текстом ячейки, а не кнопкой: таблицу копируют в Excel. С клавиатуры
 * ходят стрелками от щёлкнутой ячейки, Enter открывает проводки.
 */
function Amount({ value, onOpen }: { value: string; onOpen: () => void }) {
  return (
    <td
      className={isZero(value) ? 'pnl-amount pnl-amount--zero' : 'pnl-amount'}
      title={`${formatMoney(value)}\nДвойной клик откроет детальные данные`}
      tabIndex={-1}
      onDoubleClick={() => {
        // Двойной клик заодно выделяет число.
        getSelection()?.removeAllRanges()
        onOpen()
      }}
      onKeyDown={(e) => (e.key === 'Enter' ? onOpen() : moveFocus(e))}
    >
      {formatMoneyShort(value)}
    </td>
  )
}

function moveFocus(e: KeyboardEvent<HTMLTableCellElement>) {
  const { cellIndex, parentElement } = e.currentTarget
  const row = parentElement as HTMLTableRowElement
  const next = {
    ArrowLeft: row.cells[cellIndex - 1],
    ArrowRight: row.cells[cellIndex + 1],
    ArrowUp: (row.previousElementSibling as HTMLTableRowElement | null)?.cells[cellIndex],
    ArrowDown: (row.nextElementSibling as HTMLTableRowElement | null)?.cells[cellIndex],
  }[e.key]
  if (!next || next.tabIndex !== -1 || next.tagName !== 'TD') return
  e.preventDefault()
  next.focus()
}

/** Период колонки выбирается в её заголовке. Занятые другими колонками недоступны: повтор API отвергает. */
function ColumnSelect({ columns, position, today, onChange }: {
  columns: Columns
  position: number
  today: string
  onChange: (keys: string[]) => void
}) {
  const { grain, keys } = columns
  const current = keys[position]!
  const option = (key: string) => ({ value: key, label: periodTitle(grain, key), disabled: key !== current && keys.includes(key) })
  const years = yearChoices(keys, today)

  return (
    <Select
      label={`Период колонки ${position + 1}`}
      hideLabel
      value={current}
      onChange={(key) => onChange(keys.with(position, key))}
      options={grain === 'year' ? years.map((y) => option(String(y))) : []}
      groups={grain === 'year' ? [] : years.map((y) => ({ title: String(y), options: periodsOfYear(grain, y).map(option) }))}
    />
  )
}

const noItem = 'Проводки без статьи'

const unnamed: Record<PnlNode['dim'], string> = { division: 'Без подразделения', sub_item: 'Без подстатьи' }

/** В отчёте подразделения оно входит и в отбор проводок, и в заголовок их окна. */
function inDivision(division: Ref | undefined, name: string, filter: Filter): Pick<Row, 'path' | 'filter'> {
  return division ? { path: [division.name, name], filter: { ...filter, division: [division.id] } } : { path: [name], filter }
}

function lineRow(line: PnlLine, division?: Ref): Row {
  const row: Row = { id: line.code, name: line.title, ...inDivision(division, line.title, { line: line.code }), values: line.values, children: [] }
  return { ...row, children: childRows(row, line.children) }
}

function childRows(parent: Row, nodes: PnlNode[] | undefined): Row[] {
  return (nodes ?? []).map((n) => {
    const name = n.name || unnamed[n.dim]
    const row: Row = {
      id: `${parent.id}/${n.dim}:${n.id ?? ''}`,
      name,
      path: [...parent.path, name],
      filter: { ...parent.filter, [n.dim]: [n.id ?? 0] },
      values: n.values,
      children: [],
    }
    return { ...row, children: childRows(row, n.children) }
  })
}

function expandableIds(row: Row): string[] {
  return row.children.length === 0 ? [] : [row.id, ...row.children.flatMap(expandableIds)]
}
