import { useState } from 'react'
import { ToggleButton } from 'react-aria-components'
import { useSearchParams } from 'wouter'

import type { Me } from '@/api'
import { formatDateTime, today as todayInAlmaty } from '@/format'
import { formatMoney } from '@/money'
import { periodsOfYear, periodTitle, yearChoices } from '@/pages/pnl/periods'
import { SnapshotSelect } from '@/pages/SnapshotSelect'
import { StaleAlert } from '@/pages/StaleAlert'
import { Button, Loading } from '@/ui/Button'
import { Card, ErrorAlert } from '@/ui/Card'
import { MultiSelect, Select } from '@/ui/Select'

import { ColumnPicker } from './ColumnPicker'
import { loadColumns, saveColumns } from './columns'
import { ExportButtons } from './ExportButtons'
import { BLANK, parseFilters, subItemsOf, toQuery, type Filters } from './filters'
import { useDictionaries, useTransactions } from './queries'
import { TransactionsTable } from './TransactionsTable'

/** Отборы — в адресе страницы, как у ОПиУ: их можно переслать ссылкой, «Назад» отменяет выбор. */
export default function TransactionsPage({ me }: { me: Me }) {
  const [params, setParams] = useSearchParams()
  const [columns, setColumns] = useState(loadColumns)
  const today = todayInAlmaty()

  const filters = parseFilters(params, today)
  const list = useTransactions(toQuery(filters))
  const first = list.data?.pages[0]
  const rows = list.data?.pages.flatMap((p) => p.items) ?? []

  const update = (changes: Partial<Filters>) =>
    setParams((prev) => {
      const next = new URLSearchParams(prev)
      for (const [name, value] of Object.entries(changes)) {
        const text = value === undefined ? '' : value === true ? '1' : String(value)
        if (text === '') next.delete(name)
        else next.set(name, text)
      }
      return next
    })

  return (
    <Card title="Детальные данные">
      <div className="ui-toolbar">
        <PeriodSelects filters={filters} today={today} onChange={update} />
        <SnapshotSelect value={filters.snapshot} shown={list.isPlaceholderData ? undefined : first?.snapshot} onChange={(snapshot) => update({ snapshot })} />
      </div>
      <div className="ui-toolbar">
        <DictionaryFilters filters={filters} blankItem={me.sees_unmapped} blankDivision={!me.divisions} onChange={update} />
        {/* Пропуски правит тот, кто видит и проводки без статьи; остальным список показался бы полным. */}
        {me.sees_unmapped && (
          <ToggleButton className="ui-button ui-button--secondary ui-button--md tx-gaps-toggle" isSelected={!!filters.gaps} onChange={(on) => update({ gaps: on || undefined })}>
            Только кривые данные
          </ToggleButton>
        )}
        {params.size > 0 && <Button onPress={() => setParams({})}>Сбросить отборы</Button>}
        <ColumnPicker
          value={columns}
          onChange={(ids) => {
            setColumns(ids)
            saveColumns(ids)
          }}
        />
      </div>

      {list.isPending && <Loading />}
      {list.isError && (
        <>
          <ErrorAlert error={list.error} />
          <div className="ui-toolbar">
            <Button onPress={() => void list.refetch()}>Повторить</Button>
          </div>
        </>
      )}
      {first && (
        <>
          <p className="ui-muted">
            Загружено {formatDateTime(first.snapshot.taken_at)}.{' '}
            {filters.gaps
              ? 'Проводки, где не заполнены дата, период или подразделение. Без периода месяц взят по дате.'
              : 'Месяц — учётный период, по нему же считается ОПиУ.'}
          </p>
          {first.snapshot.stale && <StaleAlert />}
          {first.total && (
            <div className="tx-summary">
              <p>
                Проводок: <strong>{first.total.count.toLocaleString('ru-RU')}</strong> на сумму <strong>{formatMoney(first.total.sum_dash)}</strong>
                {list.hasNextPage && <span className="ui-muted"> · показаны первые {rows.length.toLocaleString('ru-RU')}</span>}
              </p>
              {/* Пока грузится новый отбор, итог на экране — прежнего: файл с ним бы не сошёлся. */}
              <ExportButtons query={toQuery(filters)} columns={columns} isDisabled={rows.length === 0 || list.isPlaceholderData} />
            </div>
          )}
          {rows.length > 0 ? (
            <TransactionsTable rows={rows} columns={columns} loading={list.isPlaceholderData} gaps={filters.gaps} />
          ) : (
            <p className="ui-table__empty">Проводок по этим отборам нет</p>
          )}
          {list.hasNextPage && (
            <div className="ui-actions">
              <Button onPress={() => void list.fetchNextPage()} loading={list.isFetchingNextPage}>
                Показать ещё
              </Button>
            </div>
          )}
        </>
      )}
    </Card>
  )
}

function PeriodSelects({ filters, today, onChange }: { filters: Filters; today: string; onChange: (f: Partial<Filters>) => void }) {
  const { from, to } = filters
  const groups = yearChoices([from, to], today).map((year) => ({
    title: String(year),
    options: periodsOfYear('month', year).map((key) => ({ value: key, label: periodTitle('month', key) })),
  }))

  // Начало позже конца сдвигает и конец, и наоборот: перевёрнутого периода не бывает.
  return (
    <>
      <Select label="С месяца" value={from} onChange={(v) => onChange({ from: v, to: v > to ? v : to })} groups={groups} />
      <Select label="по" value={to} onChange={(v) => onChange({ from: v < from ? v : from, to: v })} groups={groups} />
    </>
  )
}

function DictionaryFilters({ filters, blankItem, blankDivision, onChange }: {
  filters: Filters
  /** Проводки без статьи видны не всем: остальным такой отбор всегда дал бы пустоту. */
  blankItem: boolean
  /** И проводки без подразделения: руководителю отдела видны только проводки его подразделений. */
  blankDivision: boolean
  onChange: (f: Partial<Filters>) => void
}) {
  const { data, error } = useDictionaries(filters.snapshot)
  if (error) return <ErrorAlert error={error} />
  if (!data) return null

  const options = (refs: { id: number; name: string }[], blank: boolean) => [
    ...refs.map((r) => ({ value: String(r.id), label: r.name })),
    ...(blank ? [{ value: String(BLANK), label: 'Не заполнено' }] : []),
  ]
  // Подстатья другой статьи дала бы пустую таблицу без видимой причины — снимается вместе со статьёй.
  const setItems = (item: number[]) => {
    const left = new Set(subItemsOf(data, item).map((s) => s.id))
    onChange({ item, sub_item: filters.sub_item.filter((id) => id === BLANK || left.has(id)) })
  }

  return (
    <>
      <MultiSelect label="Статья" value={filters.item.map(String)} onChange={(v) => setItems(v.map(Number))} options={options(data.items, blankItem)} />
      <MultiSelect
        label="Подстатья"
        value={filters.sub_item.map(String)}
        onChange={(v) => onChange({ sub_item: v.map(Number) })}
        options={options(subItemsOf(data, filters.item), true)}
      />
      {/* У руководителя одного отдела выбирать не из чего. */}
      {data.divisions.length > 1 && (
        <MultiSelect
          label="Подразделение"
          value={filters.division.map(String)}
          onChange={(v) => onChange({ division: v.map(Number) })}
          options={options(data.divisions, blankDivision)}
        />
      )}
    </>
  )
}
