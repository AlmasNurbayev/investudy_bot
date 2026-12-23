import { Bar, BarChart, CartesianGrid, ReferenceLine, Tooltip, XAxis, YAxis, type TooltipContentProps } from 'recharts'

import type { Grain, PnlExpenses, PnlReport } from '@/api'
import { formatMoneyShort, isZero } from '@/money'
import { periodTitle } from '@/pages/pnl/periods'

interface Series {
  key: string
  name: string
  /** Номер цвета; последний — серый, у «остальных». */
  color: number
  values: string[]
}

interface Point {
  title: string
  closed: boolean
  total: string
  parts: Series[]
  /** Место периода в values. */
  index: number
  /** Высоты слоёв. Единственное место, где сумма становится числом: на пиксели точности хватает. */
  heights: number[]
}

const OTHERS_COLOR = 6

const compact = new Intl.NumberFormat('ru-RU', { notation: 'compact', maximumFractionDigits: 1 })
const tick = { fill: 'var(--inv-color-text-secondary)', fontSize: 12 }

/** Расходы каждого периода столбцом, слои — подстатьи. Что считать расходом и что крупнейшим, решает сервер. */
export function ExpensesChart({ report, expenses, grain }: { report: PnlReport; expenses: PnlExpenses; grain: Grain }) {
  const series = toSeries(expenses)
  const points = report.columns.map((c, index): Point => ({
    title: periodTitle(grain, c.key),
    closed: c.closed,
    total: expenses.total[index]!,
    parts: series,
    index,
    heights: series.map((s) => Number(s.values[index])),
  }))
  const open = points.filter((p) => !p.closed).map((p) => p.title)
  const sections = report.lines.filter((l) => expenses.lines.includes(l.code)).map((l) => l.title)

  return (
    <section aria-labelledby="division-expenses">
      <h2 id="division-expenses" className="dash-title">
        Расходы по подстатьям
      </h2>
      <p className="ui-muted">
        Вошли разделы: {sections.join(', ')}.{open.length > 0 && ` Ещё не закрыты: ${open.join(', ')}.`}
      </p>
      {series.length === 0 ? (
        <p className="ui-table__empty">Расходов за эти периоды нет</p>
      ) : (
        <>
          <ul className="dash-legend">
            {series.map((s) => (
              <li key={s.key} className={`dash-key dash-key--division-${s.color}`}>
                {s.name}
              </li>
            ))}
          </ul>
          {/* key: Recharts кладёт слои в порядке их появления, и новая подстатья оказалась бы сверху. */}
          <BarChart key={series.map((s) => s.key).join()} responsive className="dash-chart" data={points} stackOffset="sign" barCategoryGap="25%" margin={{ top: 8, right: 0, bottom: 0, left: 0 }} title="Расходы по подстатьям">
            <CartesianGrid vertical={false} stroke="var(--inv-color-border)" />
            <XAxis dataKey="title" tick={tick} tickLine={false} axisLine={false} interval="equidistantPreserveStart" />
            <YAxis width="auto" tick={tick} tickLine={false} axisLine={false} tickFormatter={(v: number) => compact.format(v).replace('-', '−')} />
            <ReferenceLine y={0} stroke="var(--inv-color-text-secondary)" />
            <Tooltip isAnimationActive={false} cursor={{ fill: 'var(--inv-color-bg)', stroke: 'none' }} content={Readout} />
            {series.map((s, i) => (
              <Bar
                key={s.key}
                name={s.name}
                dataKey={`heights[${i}]`}
                stackId="expenses"
                maxBarSize={56}
                fill={`var(--dash-division-${s.color})`}
                stroke="var(--inv-color-surface)"
                strokeWidth={1}
                isAnimationActive={false}
              />
            ))}
          </BarChart>
        </>
      )}
    </section>
  )
}

/** Цвет крупнейшим — по порядку id, а не по месту: иначе при смене периодов они менялись бы цветами. */
function toSeries({ largest, others }: PnlExpenses): Series[] {
  const ids = largest.map((e) => e.id ?? 0).sort((a, b) => a - b)
  const series = largest.map(
    ({ id = 0, name, values }): Series => ({ key: String(id), name: name || 'Без подстатьи', color: ids.indexOf(id ?? 0), values }),
  )
  if (others.count > 0) series.push({ key: 'others', name: `Остальные (${others.count})`, color: OTHERS_COLOR, values: others.values })
  return series
}

function Readout({ active, payload }: TooltipContentProps) {
  const point = payload[0]?.payload as Point | undefined
  if (!active || !point) return null

  return (
    <div className="dash-readout">
      <div className="ui-muted">
        {point.title}
        {!point.closed && ', не закрыт'}
      </div>
      <div>
        Всего: <strong>{formatMoneyShort(point.total)}</strong>
      </div>
      {point.parts.map((s) => {
        const value = s.values[point.index]!
        return (
          !isZero(value) && (
            <div key={s.key} className={`dash-key dash-key--division-${s.color}`}>
              <strong>{formatMoneyShort(value)}</strong> {s.name}
            </div>
          )
        )
      })}
    </div>
  )
}
