import { useLayoutEffect, useRef, useState, type ReactNode } from 'react'

import type { PnlLine, PnlNode, PnlReport } from '@/api'
import { formatMoney, formatMoneyShort, isZero } from '@/money'
import { Button } from '@/ui/Button'
import { Select } from '@/ui/Select'

import { isUnfinished, periodsOfYear, periodTitle, yearChoices, type Columns } from './periods'

interface Row {
  /** Путь до строки: по нему она остаётся раскрытой при смене колонок и среза. */
  id: string
  name: string
  values: string[]
  children: Row[]
}

export function PnlTable({ report, columns, today, loading, onColumnsChange }: {
  report: PnlReport
  columns: Columns
  today: string
  loading: boolean
  onColumnsChange: (keys: string[]) => void
}) {
  const [open, setOpen] = useState<ReadonlySet<string>>(new Set())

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

  const lines = report.lines.map((line) => ({ line, row: lineRow(line) }))
  const expandable = lines.flatMap(({ row }) => expandableIds(row))
  const allOpen = expandable.length > 0 && expandable.every((id) => open.has(id))

  const toggle = (id: string) =>
    setOpen((prev) => {
      const next = new Set(prev)
      if (!next.delete(id)) next.add(id)
      return next
    })

  // Сумма ищется по ключу колонки: пока грузится новая, остальные показывают свои цифры, а не чужие.
  const positions = columns.keys.map((key) => report.columns.findIndex((c) => c.key === key))
  const cells = (values: string[]) =>
    positions.map((p, i) => <Amount key={columns.keys[i]} value={p < 0 ? undefined : values[p]} />)

  const renderRows = (row: Row, level: number, code?: string, total?: boolean): ReactNode[] => {
    const isOpen = open.has(row.id)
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
        {cells(row.values)}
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
                <Button size="sm" onPress={() => setOpen(new Set(allOpen ? [] : expandable))}>
                  {allOpen ? 'Свернуть всё' : 'Раскрыть всё'}
                </Button>
              )}
            </th>
            {columns.keys.map((key, i) => (
              <th key={key} scope="col">
                <ColumnSelect columns={columns} position={i} today={today} onChange={onColumnsChange} />
                {isUnfinished(columns.grain, key, today) && <div className="pnl-unfinished">не закончен</div>}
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
                  <span className="pnl-name">{u.item || 'Проводки без статьи'}</span>
                </th>
                {cells(u.values)}
              </tr>
            ))}
          </tbody>
        )}
      </table>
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

/** undefined — сумма этой колонки ещё грузится. */
function Amount({ value }: { value: string | undefined }) {
  if (value === undefined) return <td className="pnl-amount pnl-amount--zero">…</td>
  return (
    <td className={isZero(value) ? 'pnl-amount pnl-amount--zero' : 'pnl-amount'} title={formatMoney(value)}>
      {formatMoneyShort(value)}
    </td>
  )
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

const unnamed: Record<PnlNode['dim'], string> = { division: 'Без подразделения', sub_item: 'Без подстатьи' }

function lineRow(line: PnlLine): Row {
  return { id: line.code, name: line.title, values: line.values, children: childRows(line.code, line.children) }
}

function childRows(parent: string, nodes: PnlNode[] | undefined): Row[] {
  return (nodes ?? []).map((n) => {
    const id = `${parent}/${n.dim}:${n.id ?? ''}`
    return { id, name: n.name || unnamed[n.dim], values: n.values, children: childRows(id, n.children) }
  })
}

function expandableIds(row: Row): string[] {
  return row.children.length === 0 ? [] : [row.id, ...row.children.flatMap(expandableIds)]
}
