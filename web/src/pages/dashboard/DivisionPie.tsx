import { Pie, PieChart, Tooltip, type PieLabelRenderProps, type TooltipContentProps } from 'recharts'

import type { Dashboard } from '@/api'
import { formatMoney, formatMoneyShort, shares } from '@/money'

interface Slice {
  key: string
  name: string
  sum: string
  /** null — возвратов больше, чем доходов: сектора у такой суммы нет. */
  share: string | null
  /** Номер цвета; последний — серый, общий для всех, кому цвета не хватило. */
  color: number
  /** Угол сектора. Как и высота столбца, единственное место, где сумма становится числом. */
  size: number
  fill: string
}

/** Цветов, различимых в любой паре, в том числе при дальтонизме: на круге рядом может оказаться любая. */
const COLORS = 6

/** Доля, с которой метка помещается у сектора; у мелких она налезла бы на соседнюю. */
const LABEL_FROM = 0.04

/** Выручка подразделений за текущий месяц. От галочек годов не зависит. */
export function DivisionPie({ revenue }: { revenue: Dashboard['month_revenue'] }) {
  const slices = toSlices(revenue.divisions)
  const drawn = slices.filter((s) => s.share !== null)

  return (
    <section className="ui-card" aria-labelledby="dash-divisions">
      <div className="ui-card__body">
        <h2 id="dash-divisions" className="dash-title">
          Выручка подразделений, {revenue.title}
        </h2>
        <p className="ui-muted">Доходы от основной деятельности минус возвраты по ней. Месяц ещё идёт.</p>
        {slices.length === 0 ? (
          <p className="ui-table__empty">Выручки за этот месяц ещё нет</p>
        ) : (
          <div className="dash-divisions">
            {drawn.length > 0 && (
              <PieChart responsive className="dash-pie" title={`Выручка подразделений, ${revenue.title}`}>
                <Pie
                  data={drawn}
                  dataKey="size"
                  nameKey="name"
                  outerRadius="66%"
                  // Сверху и по часовой стрелке, от большего к меньшему.
                  startAngle={90}
                  endAngle={-270}
                  stroke="var(--inv-color-surface)"
                  strokeWidth={drawn.length > 1 ? 2 : 0}
                  isAnimationActive={false}
                  label={SliceLabel}
                  labelLine={false}
                />
                <Tooltip isAnimationActive={false} content={Readout} />
              </PieChart>
            )}
            <SliceTable slices={slices} total={revenue.total} />
          </div>
        )}
      </div>
    </section>
  )
}

function toSlices(divisions: Dashboard['month_revenue']['divisions']): Slice[] {
  const parts = shares(divisions.map((d) => d.sum))
  // Цвета — крупнейшим, и среди них по порядку id, а не по месту: обогнав соседа,
  // подразделение цвета не меняет.
  const colored = divisions.slice(0, COLORS).map((d) => d.id ?? 0).sort((a, b) => a - b)
  return divisions.map((d, i) => {
    const place = colored.indexOf(d.id ?? 0)
    const color = place < 0 ? COLORS : place
    return {
      key: String(d.id ?? 0),
      name: d.name || 'Без подразделения',
      sum: d.sum,
      share: parts[i] ?? null,
      color,
      size: Number(d.sum),
      fill: `var(--dash-division-${color})`,
    }
  })
}

/** Метка сектора: доля и сумма. Чей он, говорят цвет, таблица рядом и подсказка. */
function SliceLabel({ x, y, textAnchor, percent, payload }: PieLabelRenderProps) {
  const slice = payload as Slice
  if ((percent ?? 0) < LABEL_FROM) return null
  return (
    <text x={x} y={y} textAnchor={textAnchor} className="dash-pie__label">
      <tspan x={x} dy="-0.2em" className="dash-pie__share">
        {slice.share}
      </tspan>
      <tspan x={x} dy="1.25em">
        {formatMoneyShort(slice.sum)}
      </tspan>
    </text>
  )
}

function Readout({ active, payload }: TooltipContentProps) {
  const slice = payload[0]?.payload as Slice | undefined
  if (!active || !slice) return null
  return (
    <div className="dash-readout">
      <div className={keyClass(slice)}>{slice.name}</div>
      <strong>{formatMoneyShort(slice.sum)}</strong> · {slice.share}
    </div>
  )
}

/** Все подразделения, и с мелкими секторами, и с минусом; отсюда же цифры копируют. */
function SliceTable({ slices, total }: { slices: Slice[]; total: string }) {
  const minus = slices.some((s) => s.share === null)

  return (
    <div className="dash-divisions__table">
      <div className="ui-table-wrap">
        <table className="ui-table" aria-label="Выручка подразделений">
          <thead>
            <tr>
              <th>Подразделение</th>
              <th className="pnl-amount">Сумма</th>
              <th className="pnl-amount">Доля</th>
            </tr>
          </thead>
          <tbody>
            {slices.map((s) => (
              <tr key={s.key}>
                <th scope="row">
                  <span className={s.share === null ? undefined : keyClass(s)}>{s.name}</span>
                </th>
                <td className="pnl-amount" title={formatMoney(s.sum)}>
                  {formatMoneyShort(s.sum)}
                </td>
                <td className="pnl-amount">{s.share ?? '—'}</td>
              </tr>
            ))}
          </tbody>
          <tfoot>
            <tr>
              <th scope="row">Итого</th>
              <td className="pnl-amount" title={formatMoney(total)}>
                {formatMoneyShort(total)}
              </td>
              <td className="pnl-amount">{minus ? '—' : '100 %'}</td>
            </tr>
          </tfoot>
        </table>
      </div>
      {minus && <p className="ui-muted">Где возвратов больше, чем доходов, доли нет: на диаграмме такого подразделения не видно, доли посчитаны без него.</p>}
    </div>
  )
}

function keyClass({ color }: Slice): string {
  return `dash-key dash-key--division-${color}`
}
