import { Pie, PieChart, Tooltip, type PieLabelRenderProps, type TooltipContentProps } from 'recharts'

import type { Dashboard } from '@/api'
import { formatMoney, formatMoneyShort, shares } from '@/money'
import { Select } from '@/ui/Select'

type MonthRevenue = Dashboard['division_revenue'][number]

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

/** Выручка подразделений за выбранный месяц, без выбора — за текущий. От галочек годов не зависит. */
export function DivisionPie({ months, chosen, onChoose }: {
  /** От старого к новому, последний — текущий. */
  months: MonthRevenue[]
  /** Месяц из адреса; ссылка могла устареть, и тогда показывается текущий. */
  chosen: string | null
  /** null — текущий: в адрес он не пишется, и через месяц ссылка покажет свежий. */
  onChoose: (month: string | null) => void
}) {
  const current = months.at(-1)!
  const revenue = months.find((m) => m.month === chosen) ?? current
  const slices = toSlices(revenue.divisions, colorsOf(months))
  const drawn = slices.filter((s) => s.share !== null)

  return (
    <section className="ui-card" aria-labelledby="dash-divisions">
      <div className="ui-card__body">
        <div className="dash-divisions__head">
          <h2 id="dash-divisions" className="dash-title">
            Выручка подразделений
          </h2>
          <Select
            label="Месяц"
            value={revenue.month}
            onChange={(m) => onChoose(m === current.month ? null : m)}
            options={months.toReversed().map((m) => ({ value: m.month, label: m.title }))}
          />
        </div>
        <p className="ui-muted">
          Доходы от основной деятельности минус возвраты по ней.
          {revenue === current ? ' Месяц ещё идёт.' : !revenue.closed && ' Месяц не закрыт: проводки за него ещё вносят.'}
        </p>
        {slices.length === 0 ? (
          <p className="ui-table__empty">{revenue === current ? 'Выручки за этот месяц ещё нет' : 'Выручки за этот месяц нет'}</p>
        ) : (
          <div className="dash-divisions">
            {drawn.length > 0 && (
              <PieChart responsive className="dash-pie" title={`Выручка подразделений, ${revenue.title}`}>
                <Pie
                  data={drawn}
                  dataKey="size"
                  nameKey="name"
                  outerRadius="74%"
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

/**
 * Цвета подразделений, одни на все месяцы: иначе при смене месяца они менялись бы местами.
 * Достаются крупнейшим за всё время, по порядку id.
 */
function colorsOf(months: MonthRevenue[]): number[] {
  const totals = new Map<number, number>()
  for (const { id = 0, sum } of months.flatMap((m) => m.divisions)) {
    totals.set(id, (totals.get(id) ?? 0) + Number(sum))
  }
  const largest = [...totals].sort((a, b) => b[1] - a[1]).slice(0, COLORS)
  return largest.map(([id]) => id).sort((a, b) => a - b)
}

function toSlices(divisions: MonthRevenue['divisions'], colors: number[]): Slice[] {
  const parts = shares(divisions.map((d) => d.sum))
  return divisions.map((d, i) => {
    const place = colors.indexOf(d.id ?? 0)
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
