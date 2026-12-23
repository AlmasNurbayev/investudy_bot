import { useQuery } from '@tanstack/react-query'
import { useSearchParams } from 'wouter'

import { api, unwrap, type Dashboard, type DashboardSeries, type Me } from '@/api'
import { formatDateTime, today } from '@/format'
import { formatMoney, formatMoneyShort, growth } from '@/money'
import { StaleAlert } from '@/pages/StaleAlert'
import { Button, Loading } from '@/ui/Button'
import { Alert, Card, ErrorAlert } from '@/ui/Card'
import { Checkboxes } from '@/ui/Checkboxes'

import { DivisionPie } from './DivisionPie'
import { YearChart } from './YearChart'
import { chosenYears, pickYears, yearsParam } from './years'

/** Показатели по компании за выбранные годы. Цифры у всех ролей одни и те же. */
export default function DashboardPage({ me }: { me: Me }) {
  const [params, setParams] = useSearchParams()
  const { data, error, isPending, refetch } = useQuery({
    queryKey: ['dashboard'],
    queryFn: () => unwrap(api.GET('/api/dashboard')),
  })

  if (isPending) return <Loading />
  if (!data) {
    return (
      <Card title="Дашборд">
        <ErrorAlert error={error} />
        <Button onPress={() => void refetch()}>Повторить</Button>
      </Card>
    )
  }

  // Сервер отдаёт все годы сразу, поэтому галочки только прячут лишние — без нового запроса.
  const chosen = chosenYears(data.years, params.get('years'))
  const shown = pickYears(data, chosen)
  const currentYear = data.years.at(-1)!.year
  const thisYear = Number(today().slice(0, 4))
  const range = totalRange(data)

  /** null — выбор по умолчанию, в адресе его нет. */
  const update = (name: string, value: string | null) =>
    setParams((prev) => {
      const next = new URLSearchParams(prev)
      if (value === null) next.delete(name)
      else next.set(name, value)
      return next
    })

  return (
    <div className="dash">
      <Card title="Дашборд">
        <Checkboxes
          label="Годы"
          value={chosen.map(String)}
          onChange={(years) => update('years', yearsParam(data.years, years.map(Number)))}
          options={data.years.map((y) => ({
            value: String(y.year),
            label: y.has_data ? String(y.year) : `${y.year} — нет данных`,
            disabled: !y.has_data,
          }))}
        />
        <p className="ui-muted">
          Цифры по всей компании, в тенге. Загружено {formatDateTime(data.snapshot.taken_at)}.
          {range ? ` Итоги — за закрытые месяцы, ${range}.` : ' Итоги появятся, когда закроется январь.'}
          {data.closing_days > 0 && ` Месяц закрывается через ${data.closing_days} дн. после его конца.`}
          {/* В начале года сервер ещё показывает прошлый. */}
          {thisYear > currentYear && ` ${thisYear} год появится здесь, когда закроется декабрь.`}
        </p>
        {data.snapshot.stale && <StaleAlert />}
        {data.incomplete && me.sees_unmapped && (
          <Alert tone="warning" title="Цифры неполные">
            Есть статьи, не отнесённые ни к одной строке отчёта. Они показаны под таблицей ОПиУ.
          </Alert>
        )}
      </Card>
      <DivisionPie months={data.division_revenue} chosen={params.get('month')} onChoose={(month) => update('month', month)} />
      {shown.series.map((s) => (
        <SeriesCard key={s.code} data={shown} series={s} range={range} currentYear={currentYear} />
      ))}
      <MonthsCard data={shown} range={range} currentYear={currentYear} />
    </div>
  )
}

/** «Янв–Ноя» — месяцы, вошедшие в итоги; null — закрытых нет. */
function totalRange({ months, total_months }: Dashboard): string | null {
  const first = months[0]
  const last = months[total_months - 1]
  if (!first || !last) return null
  return first === last ? first.title : `${first.title}–${last.title}`
}

interface PartProps {
  /** Дашборд только с выбранными годами. */
  data: Dashboard
  range: string | null
  /** Последний год дашборда: последние месяцы не закрыты только у него; среди выбранных его может не быть. */
  currentYear: number
}

function SeriesCard({ data, series, range, currentYear }: PartProps & { series: DashboardSeries }) {
  // Крупно — самый новый из выбранных лет, остальные сравниваются с ним.
  const latest = series.years.at(-1)!

  return (
    <section className={`ui-card dash-series dash-series--${series.code}`} aria-labelledby={`dash-${series.code}`}>
      <div className="ui-card__body">
        <h2 id={`dash-${series.code}`} className="dash-title">
          {series.title}
        </h2>
        {range && (
          <div className="dash-total">
            <strong className="dash-value" title={formatMoney(latest.total)}>
              {formatMoneyShort(latest.total)}
            </strong>
            <div className="ui-muted">
              <div>
                {range} {latest.year}
              </div>
              {series.years.slice(0, -1).toReversed().map((y) => {
                const change = growth(latest.total, y.total)
                return (
                  <div key={y.year}>
                    <span title={formatMoney(y.total)}>{formatMoneyShort(y.total)}</span> за {range} {y.year}
                    {change && ` (${latest.year} к ${y.year}: ${change})`}
                  </div>
                )
              })}
            </div>
          </div>
        )}
        <YearChart months={data.months} series={series} currentYear={currentYear} />
      </div>
    </section>
  )
}

/** Те же цифры таблицей: на графике точных сумм нет, а отсюда их копируют. */
function MonthsCard({ data, range, currentYear }: PartProps) {
  const { months, series, years } = data
  const hasCurrent = years.some((y) => y.year === currentYear)
  const row = (value: (y: DashboardSeries['years'][number]) => string) =>
    series.flatMap((s) =>
      s.years.map((y, i) => {
        const amount = value(y)
        return (
          <td key={`${s.code}-${y.year}`} className={amountClass(i)} title={formatMoney(amount)}>
            {formatMoneyShort(amount)}
          </td>
        )
      }),
    )

  return (
    <section className="ui-card dash-months" aria-labelledby="dash-months">
      <div className="ui-card__body">
        <h2 id="dash-months" className="dash-title">
          По месяцам
        </h2>
        <div className="ui-table-wrap">
          <table className="ui-table">
            <thead>
              <tr>
                <th rowSpan={2}>Месяц</th>
                {series.map((s) => (
                  <th key={s.code} colSpan={years.length} scope="colgroup" className="dash-group">
                    {s.title}
                  </th>
                ))}
              </tr>
              <tr>
                {series.flatMap((s) =>
                  s.years.map(({ year }, i) => (
                    <th key={`${s.code}-${year}`} scope="col" className={amountClass(i)}>
                      {year}
                    </th>
                  )),
                )}
              </tr>
            </thead>
            <tbody>
              {months.map((m, i) => (
                <tr key={m.month}>
                  <th scope="row">
                    {m.title}
                    {m.started && !m.closed && hasCurrent && <span className="ui-muted"> (не закрыт)</span>}
                  </th>
                  {row((y) => y.values[i] ?? '')}
                </tr>
              ))}
            </tbody>
            {range && (
              <tfoot>
                <tr>
                  <th scope="row">Итого {range}</th>
                  {row((y) => y.total)}
                </tr>
              </tfoot>
            )}
          </table>
        </div>
      </div>
    </section>
  )
}

/** Перед первым годом показателя — заметная линия, между годами — тонкая. */
function amountClass(yearIndex: number): string {
  return yearIndex === 0 ? 'pnl-amount dash-group' : 'pnl-amount'
}
