import { Bar, BarChart, CartesianGrid, Rectangle, ReferenceLine, Tooltip, XAxis, YAxis, type BarShapeProps, type TooltipContentProps } from 'recharts'

import type { Dashboard, DashboardSeries } from '@/api'
import { formatMoneyShort } from '@/money'

interface Point {
  title: string
  years: {
    year: number
    /** Точная сумма — для подсказки; null — месяц ещё не начался. */
    value: string | null
    /** Высота столбца. Единственное место, где сумма становится числом: на пиксели точности хватает. */
    height: number | null
    /** Цвет года: 0 — текущий, 1 — прошлый, 2 — позапрошлый, open — незакрытый месяц. */
    tone: string
  }[]
}

const compact = new Intl.NumberFormat('ru-RU', { notation: 'compact', maximumFractionDigits: 1 })
const tick = { fill: 'var(--inv-color-text-secondary)', fontSize: 12 }

/** Месяцы выбранных лет рядом, от старого к новому. Цвет закреплён за годом и от выбора не зависит. */
export function YearChart({ months, series, currentYear }: { months: Dashboard['months']; series: DashboardSeries; currentYear: number }) {
  const points = months.map((m, i): Point => ({
    title: m.title,
    years: series.years.map(({ year, values }) => {
      const value = values[i] ?? null
      const tone = !m.closed && year === currentYear ? 'open' : String(currentYear - year)
      return { year, value, height: value === null ? null : Number(value), tone }
    }),
  }))
  const open = series.years.some((y) => y.year === currentYear) ? months.filter((m) => m.started && !m.closed).map((m) => m.title) : []

  return (
    <>
      <ul className="dash-legend">
        {series.years.map(({ year }) => (
          <li key={year} className={`dash-key dash-key--${currentYear - year}`}>
            {year}
          </li>
        ))}
        {open.length > 0 && (
          <li className="dash-key dash-key--open">
            {open.join(', ')} {currentYear} — {open.length > 1 ? 'не закрыты' : 'не закрыт'}
          </li>
        )}
      </ul>
      {/* key: Recharts ставит столбцы в порядке их появления, и добавленный год оказался бы последним. */}
      <BarChart key={series.years.map((y) => y.year).join()} responsive className="dash-chart" data={points} barGap={2} barCategoryGap="20%" margin={{ top: 8, right: 0, bottom: 0, left: 0 }} title={`${series.title} по месяцам`}>
        <CartesianGrid vertical={false} stroke="var(--inv-color-border)" />
        <XAxis dataKey="title" tick={tick} tickLine={false} axisLine={false} interval="equidistantPreserveStart" />
        <YAxis width="auto" tick={tick} tickLine={false} axisLine={false} tickFormatter={(v: number) => compact.format(v).replace('-', '−')} />
        <ReferenceLine y={0} stroke="var(--inv-color-text-secondary)" />
        <Tooltip isAnimationActive={false} cursor={{ fill: 'var(--inv-color-bg)', stroke: 'none' }} content={Readout} />
        {series.years.map(({ year }, i) => (
          <Bar key={year} name={String(year)} dataKey={`years[${i}].height`} maxBarSize={24} radius={[4, 4, 0, 0]} isAnimationActive={false} shape={YearBar} />
        ))}
      </BarChart>
    </>
  )
}

function YearBar(props: BarShapeProps) {
  const year = (props.payload as Point).years.find((y) => String(y.year) === props.name)
  return <Rectangle {...props} fill={`var(--dash-year-${year?.tone})`} />
}

function Readout({ active, payload }: TooltipContentProps) {
  const point = payload[0]?.payload as Point | undefined
  if (!active || !point) return null

  return (
    <div className="dash-readout">
      <div className="ui-muted">{point.title}</div>
      {point.years.map((y) =>
        y.value === null ? (
          <div key={y.year} className="ui-muted">
            {y.year} — ещё не начался
          </div>
        ) : (
          <div key={y.year} className={`dash-key dash-key--${y.tone}`}>
            <strong>{formatMoneyShort(y.value)}</strong> {y.year}
            {y.tone === 'open' && ', не закрыт'}
          </div>
        ),
      )}
    </div>
  )
}
