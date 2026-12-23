import type { ReactNode } from 'react'
import { useSearchParams } from 'wouter'

import type { Grain, Me, PnlReport, Ref } from '@/api'
import { PnlCard } from '@/pages/pnl/PnlCard'
import { useDictionaries } from '@/pages/transactions/queries'
import { Button, Loading } from '@/ui/Button'
import { Card, ErrorAlert } from '@/ui/Card'
import { Select } from '@/ui/Select'

import { ExpensesChart } from './ExpensesChart'

/** ОПиУ одного подразделения. У руководителя отдела оно своё, остальные выбирают из списка. */
export default function DivisionPage({ me }: { me: Me }) {
  return me.division ? <Report division={me.division} title={`Подразделение: ${me.division.name}`} /> : <ChosenDivision />
}

function ChosenDivision() {
  const [params, setParams] = useSearchParams()
  const { data, error, isPending, refetch } = useDictionaries(Number(params.get('snapshot')) || undefined)

  // Ссылка могла устареть, а в старом срезе подразделения могло ещё не быть: показывается первое из списка.
  const divisions = data?.divisions ?? []
  const division = divisions.find((d) => String(d.id) === params.get('division')) ?? divisions[0]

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
        {data && <p className="ui-table__empty">Проводок с подразделениями нет</p>}
      </Card>
    )
  }

  const choose = (id: string) =>
    setParams((prev) => {
      const next = new URLSearchParams(prev)
      next.set('division', id)
      return next
    })

  return (
    <Report
      division={division}
      title="Подразделение"
      controls={<Select label="Подразделение" value={String(division.id)} onChange={choose} options={divisions.map((d) => ({ value: String(d.id), label: d.name }))} />}
    />
  )
}

function Report(props: { division: Ref; title: string; controls?: ReactNode }) {
  return <PnlCard {...props} chart={expensesChart} />
}

const expensesChart = (report: PnlReport, grain: Grain) => report.expenses && <ExpensesChart report={report} expenses={report.expenses} grain={grain} />
