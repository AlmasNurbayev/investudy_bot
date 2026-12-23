import type { ReactNode } from 'react'
import { useSearchParams } from 'wouter'

import type { Grain, PnlReport, Ref } from '@/api'
import { formatDateTime, today as todayInAlmaty } from '@/format'
import { SnapshotSelect } from '@/pages/SnapshotSelect'
import { StaleAlert } from '@/pages/StaleAlert'
import { Button, Loading } from '@/ui/Button'
import { Alert, Card, ErrorAlert } from '@/ui/Card'
import { Segmented } from '@/ui/Segmented'
import { Select } from '@/ui/Select'

import { lastPeriods, parseColumns, resize, yearChoices, yearOf, type Columns } from './periods'
import { PnlTable } from './PnlTable'
import { usePnl } from './queries'

const grains: { value: Grain; label: string }[] = [
  { value: 'month', label: 'Месяц' },
  { value: 'quarter', label: 'Квартал' },
  { value: 'year', label: 'Год' },
]

/** Сколько кварталов и лет показать сразу; для месяцев число задаёт сервер. */
const defaultCount = { quarter: 4, year: 3 }

/** Всё состояние отчёта — в адресе страницы: его можно переслать ссылкой, «Назад» отменяет выбор. */
export function PnlCard({ title, division, controls, chart }: {
  title: string
  /** Отчёт одного подразделения; без него — по всем видимым. */
  division?: Ref
  /** Отборы страницы, стоят перед общими. */
  controls?: ReactNode
  /** Что показать между пояснением и таблицей. */
  chart?: (report: PnlReport, grain: Grain) => ReactNode
}) {
  const [params, setParams] = useSearchParams()
  const today = todayInAlmaty()

  const cols = params.get('cols')?.split(',') ?? []
  const grain = grains.find((g) => g.value === params.get('grain'))?.value ?? 'month'
  const snapshot = Number(params.get('snapshot')) || undefined

  const report = usePnl({ grain, cols, snapshot, division: division?.id })

  // Колонки из адреса, а если их нет — те, что выбрал сервер.
  const columns = parseColumns(cols.length > 0 ? cols : (report.data?.columns.map((c) => c.key) ?? []))

  const update = (changes: Record<string, string | null>) =>
    setParams((prev) => {
      const next = new URLSearchParams(prev)
      for (const [name, value] of Object.entries(changes)) {
        if (value === null) next.delete(name)
        else next.set(name, value)
      }
      return next
    })
  const setKeys = (keys: string[]) => update({ cols: keys.join(',') })

  const setGrain = (g: Grain) => {
    if (g === 'month') return update({ grain: null, cols: null })
    const count = Math.min(defaultCount[g], report.data?.max_columns ?? defaultCount[g])
    return update({ grain: g, cols: lastPeriods(g, yearOf(today), count, today).join(',') })
  }

  return (
    <Card title={title}>
      <div className="ui-toolbar">
        {controls}
        <Segmented label="Длина периода" value={grain} onChange={setGrain} options={grains} />
        {columns && report.data && <ColumnControls columns={columns} max={report.data.max_columns} today={today} onChange={setKeys} />}
        <SnapshotSelect
          value={snapshot}
          shown={report.isPlaceholderData ? undefined : report.data?.snapshot}
          onChange={(id) => update({ snapshot: id ? String(id) : null })}
        />
      </div>

      {report.isPending && <Loading />}
      {report.isError && (
        <>
          <ErrorAlert error={report.error} />
          <div className="ui-toolbar">
            <Button onPress={() => void report.refetch()}>Повторить</Button>
            {/* Ссылка могла устареть: срез удалён или колонки набраны с ошибкой. */}
            {params.size > 0 && <Button onPress={() => setParams({})}>Показать отчёт по умолчанию</Button>}
          </div>
        </>
      )}
      {report.data && columns && (
        <>
          <Notices report={report.data} />
          {chart && <div className="pnl-chart" aria-busy={report.isPlaceholderData}>{chart(report.data, columns.grain)}</div>}
          <PnlTable division={division} report={report.data} columns={columns} today={today} loading={report.isPlaceholderData} onColumnsChange={setKeys} />
        </>
      )}
    </Card>
  )
}

function ColumnControls({ columns, max, today, onChange }: {
  columns: Columns
  max: number
  today: string
  onChange: (keys: string[]) => void
}) {
  const { grain, keys } = columns
  const year = yearOf(keys.at(-1)!)

  return (
    <>
      {grain !== 'year' && (
        <Select
          label="Год"
          value={String(year)}
          onChange={(y) => onChange(lastPeriods(grain, Number(y), keys.length, today))}
          options={yearChoices(keys, today).map((y) => ({ value: String(y), label: String(y) }))}
        />
      )}
      <Select
        label="Колонок"
        value={String(keys.length)}
        onChange={(n) => onChange(resize(columns, Number(n)))}
        options={Array.from({ length: max }, (_, i) => ({ value: String(i + 1), label: String(i + 1) }))}
      />
    </>
  )
}

function Notices({ report }: { report: PnlReport }) {
  const { snapshot, incomplete, unmapped } = report
  return (
    <>
      <p className="ui-muted">Загружено {formatDateTime(snapshot.taken_at)}. Суммы округлены до тенге, точная видна при наведении. Двойной клик по сумме открывает её проводки.</p>
      {snapshot.stale && <StaleAlert />}
      {/* Только тем, кто видит сами статьи (финдир, учредитель, администратор): остальным с этим делать нечего. */}
      {incomplete && unmapped && (
        <Alert tone="warning" title="Отчёт неполный">
          Есть статьи, не отнесённые ни к одной строке. Они показаны под отчётом и в итоги не входят.
        </Alert>
      )}
    </>
  )
}
