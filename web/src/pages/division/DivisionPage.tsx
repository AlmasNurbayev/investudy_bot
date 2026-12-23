import { useEffect, type ReactNode } from 'react'
import { useSearchParams } from 'wouter'

import type { Grain, Me, PnlReport, Ref } from '@/api'
import { PnlCard } from '@/pages/pnl/PnlCard'
import { useDictionaries } from '@/pages/transactions/queries'
import { Button, Loading } from '@/ui/Button'
import { Card, ErrorAlert } from '@/ui/Card'
import { Select } from '@/ui/Select'

import { ExpensesChart } from './ExpensesChart'
import { loadLast, saveLast } from './last'

/** Последняя строка отчёта подразделения: у кого до неё проводок нет, того нет и в списке. */
const GROSS_PROFIT = '1'

/** ОПиУ одного подразделения. Единственное своё открывается сразу, из нескольких и из всех выбирают. */
export default function DivisionPage({ me }: { me: Me }) {
  const [own, ...others] = me.divisions ?? []
  return own && others.length === 0 ? <Report division={own} title={`Подразделение: ${own.name}`} /> : <ChosenDivision />
}

function ChosenDivision() {
  const [params, setParams] = useSearchParams()
  const { data, error, isPending, refetch } = useDictionaries(Number(params.get('snapshot')) || undefined, GROSS_PROFIT)

  // Из адреса, а без него — прошлый выбор. Ссылка могла устареть, а в старом срезе подразделения
  // могло ещё не быть: тогда показывается первое из списка.
  const divisions = data?.divisions ?? []
  const inUrl = params.get('division')
  const wanted = inUrl ?? loadLast()
  const division = divisions.find((d) => String(d.id) === wanted) ?? divisions[0]

  // Показанное подразделение — всегда в адресе: у получателя ссылки прошлый выбор свой.
  const missing = inUrl === null && division ? String(division.id) : null
  useEffect(() => {
    if (missing) setParams((prev) => withDivision(prev, missing), { replace: true })
  }, [missing, setParams])

  if (!division) {
    return (
      <Card title="Подразделение">
        {isPending && <Loading />}
        {error && (
          <>
            <ErrorAlert error={error} />
            <div className="ui-toolbar">
              <Button onPress={() => void refetch()}>Повторить</Button>
              {params.size > 0 && <Button onPress={() => setParams({})}>Показать отчёт по умолчанию</Button>}
            </div>
          </>
        )}
        {data && <p className="ui-table__empty">Подразделений с выручкой или расходами нет</p>}
      </Card>
    )
  }

  const choose = (id: string) => {
    saveLast(id)
    setParams((prev) => withDivision(prev, id))
  }

  return (
    <Report
      division={division}
      title="Подразделение"
      controls={<Select label="Подразделение" value={String(division.id)} onChange={choose} options={divisions.map((d) => ({ value: String(d.id), label: d.name }))} />}
    />
  )
}

function withDivision(params: URLSearchParams, id: string): URLSearchParams {
  const next = new URLSearchParams(params)
  next.set('division', id)
  return next
}

function Report(props: { division: Ref; title: string; controls?: ReactNode }) {
  return <PnlCard {...props} chart={expensesChart} />
}

const expensesChart = (report: PnlReport, grain: Grain) => report.expenses && <ExpensesChart report={report} expenses={report.expenses} grain={grain} />
