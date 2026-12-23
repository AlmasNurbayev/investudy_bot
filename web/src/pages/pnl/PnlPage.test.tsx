import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, it } from 'vitest'

import type { PnlReport } from '@/api'
import { today } from '@/format'
import { mockApi, renderApp } from '@/testing'

import PnlPage from './PnlPage'
import { lastPeriods, periodTitle, yearOf } from './periods'

const at = '2026-03-05T04:00:00Z'
const year = yearOf(today())

/** Отчёт с колонками keys; сумма в i-й колонке — base + i, чтобы было видно, чья она. */
function report(keys: string[], extra: Partial<PnlReport> = {}): PnlReport {
  const values = (base: number) => keys.map((_, i) => `${base + i}.00`)
  return {
    snapshot: { id: 4, taken_at: at, stale: false },
    max_columns: 12,
    columns: keys.map((key) => ({ key, title: key, from: '2026-01-01', to: '2026-02-01', closed: key !== '2026-02' })),
    lines: [
      {
        code: '1.3',
        title: 'Расходы от основной деятельности',
        kind: 'section',
        values: values(-5000),
        children: [
          { dim: 'division', id: 1, name: 'Школа', values: values(-3000), children: [{ dim: 'sub_item', id: 7, name: 'аренда', values: values(-100) }] },
          { dim: 'division', name: '', values: values(-2000) },
        ],
      },
      { code: '1', title: 'Валовая прибыль', kind: 'total', values: values(900000) },
    ],
    incomplete: false,
    ...extra,
  }
}

/** API отвечает на запрошенные колонки, без них — двумя месяцами; запросы копятся в списке. */
function mockReport(extra?: Partial<PnlReport>) {
  const queries: string[] = []
  mockApi({
    'GET /api/pnl': (req) => {
      const { searchParams } = new URL(req.url)
      queries.push(decodeURIComponent(searchParams.toString()))
      return { status: 200, body: report(searchParams.get('cols')?.split(',') ?? ['2026-01', '2026-02'], extra) }
    },
    'GET /api/snapshots': () => ({
      status: 200,
      body: { current_id: 4, items: [{ id: 5, taken_at: at, row_count: 0 }, { id: 4, taken_at: at, row_count: 10 }] },
    }),
  })
  return queries
}

const row = (name: RegExp | string) => within(screen.getByRole('rowheader', { name }).closest('tr')!)
const amounts = (name: RegExp | string) => row(name).getAllByRole('cell').map((c) => c.textContent?.replaceAll('\u00a0', ' '))

async function choose(user: ReturnType<typeof userEvent.setup>, select: RegExp, option: string) {
  await user.click(screen.getByRole('button', { name: select }))
  await user.click(await screen.findByRole('option', { name: option }))
}

it('по умолчанию колонки выбирает сервер; строки раскрываются до подстатьи', async () => {
  const queries = mockReport()
  const user = userEvent.setup()
  renderApp(<PnlPage />)

  expect(await screen.findByRole('rowheader', { name: /Валовая прибыль/ })).toBeTruthy()
  expect(queries).toEqual(['grain=month'])
  expect(amounts(/Валовая прибыль/)).toEqual(['900 000', '900 001'])
  expect(screen.queryByText('Школа')).toBeNull()
  // Закрыт ли период, решает сервер: у него срок закрытия из настроек.
  expect(screen.getAllByRole('columnheader').map((h) => h.textContent?.includes('не закрыт'))).toEqual([false, false, true])

  await user.click(screen.getByRole('button', { name: /Расходы от основной/ }))
  expect(amounts('Без подразделения')).toEqual(['−2 000', '−1 999'])
  expect(screen.queryByText('аренда')).toBeNull()

  await user.click(screen.getByRole('button', { name: 'Раскрыть всё' }))
  expect(amounts('аренда')).toEqual(['−100', '−99'])
  await user.click(screen.getByRole('button', { name: 'Свернуть всё' }))
  expect(screen.queryByText('Школа')).toBeNull()
})

it('период колонки меняется в шапке, раскрытые строки остаются', async () => {
  const queries = mockReport()
  const user = userEvent.setup()
  renderApp(<PnlPage />, '/pnl?cols=2026-01,2026-02')

  await user.click(await screen.findByRole('button', { name: /Расходы от основной/ }))
  await user.click(screen.getByRole('button', { name: /Период колонки 1/ }))
  // Занятый второй колонкой месяц выбрать нельзя: повтор API отвергает.
  expect((await screen.findByRole('option', { name: 'Фев 2026' })).getAttribute('aria-disabled')).toBe('true')
  await user.click(screen.getByRole('option', { name: 'Дек 2025' }))

  await waitFor(() => expect(queries.at(-1)).toBe('grain=month&cols=2025-12,2026-02'))
  expect(screen.getByText('Школа')).toBeTruthy()
})

it('длина периода, год и число колонок', async () => {
  const queries = mockReport()
  const user = userEvent.setup()
  renderApp(<PnlPage />)
  await screen.findByText('Валовая прибыль')

  await user.click(screen.getByRole('radio', { name: 'Квартал' }))
  const quarters = lastPeriods('quarter', year, 4, today())
  await waitFor(() => expect(queries.at(-1)).toBe(`grain=quarter&cols=${quarters.join(',')}`))
  expect(await screen.findByRole('button', { name: new RegExp(periodTitle('quarter', quarters[3]!)) })).toBeTruthy()

  await choose(user, /^\d{4} Год/, String(year - 1))
  await waitFor(() => expect(queries.at(-1)).toMatch(`cols=${year - 1}-Q1,${year - 1}-Q2,${year - 1}-Q3,${year - 1}-Q4`))

  await choose(user, /Колонок/, '2')
  await waitFor(() => expect(queries.at(-1)).toMatch(`cols=${year - 1}-Q3,${year - 1}-Q4`))

  await user.click(screen.getByRole('radio', { name: 'Месяц' }))
  expect(await screen.findByRole('button', { name: /Янв 2026/ })).toBeTruthy()
})

it('двойной клик по сумме открывает её проводки', async () => {
  const sent: string[] = []
  const tx = (id: number, sum: string) => ({ id, period: '2026-02-01', date: '2026-02-17', sum_dash: sum, sender: `ИП ${id}`, item: { id: 3, name: 'произв. расходы' } })
  const data = report(['2026-01', '2026-02'], { incomplete: true, unmapped: [{ item: 'новая', item_ids: [9], values: ['5.00', '6.00'] }] })
  data.columns[1] = { key: '2026-02', title: 'Фев 2026', from: '2026-02-01', to: '2026-03-01', closed: false }
  mockApi({
    'GET /api/pnl': () => ({ status: 200, body: data }),
    'GET /api/snapshots': () => ({ status: 200, body: { items: [] } }),
    'GET /api/transactions': (req) => {
      const { searchParams } = new URL(req.url)
      sent.push(decodeURIComponent(searchParams.toString()))
      const page = { snapshot: data.snapshot, from: '2026-02-01', to: '2026-03-01' }
      return { status: 200, body: searchParams.has('cursor') ? { ...page, items: [tx(2, '-0.50')] } : { ...page, items: [tx(1, '-98.50')], next_cursor: 'next' } }
    },
  })
  const user = userEvent.setup()
  renderApp(<PnlPage />)

  await user.click(await screen.findByRole('button', { name: 'Раскрыть всё' }))
  expect(row('аренда').getAllByRole('cell')[1]!.title).toMatch(/^−99,00\nДвойной клик откроет детальные данные$/)
  await user.dblClick(row('аренда').getAllByRole('cell')[1]!)

  const dialog = within(await screen.findByRole('dialog', { name: 'Расходы от основной деятельности → Школа → аренда' }))
  expect(await dialog.findByText('ИП 1')).toBeTruthy()
  expect(dialog.getByText('17.02.2026')).toBeTruthy()
  expect(dialog.getAllByRole('columnheader').at(-1)!.textContent).toBe('Учёт')
  expect(sent[0]).toBe('line=1.3&division=1&sub_item=7&from=2026-02-01&to=2026-03-01&snapshot=4&limit=500')

  await user.click(dialog.getByRole('button', { name: 'Показать ещё' }))
  expect(await dialog.findByText('ИП 2')).toBeTruthy()
  expect(sent[1]).toMatch(/cursor=next$/)
  expect(dialog.queryByRole('button', { name: 'Показать ещё' })).toBeNull()
  await user.click(dialog.getByRole('button', { name: 'Закрыть' }))

  // Незаполненное подразделение — отбор 0, у неразмеченной статьи — её id; Enter работает как двойной клик.
  await user.dblClick(row('Без подразделения').getAllByRole('cell')[1]!)
  await waitFor(() => expect(sent.at(-1)).toMatch(/^line=1\.3&division=0&from/))
  await user.keyboard('{Escape}')
  await user.click(row('новая').getAllByRole('cell')[0]!)
  await user.keyboard('{ArrowRight}{Enter}')
  await waitFor(() => expect(sent.at(-1)).toMatch(/^item=9&from=2026-02-01/))
})

it('неразмеченные статьи и пустая последняя загрузка видны', async () => {
  mockReport({ incomplete: true, unmapped: [{ item: '', item_ids: [0], values: ['5.00', '6.00'] }], snapshot: { id: 4, taken_at: at, stale: true } })
  renderApp(<PnlPage />)

  expect(await screen.findByText('Отчёт неполный')).toBeTruthy()
  expect(screen.getByText('Показаны не самые свежие данные')).toBeTruthy()
  expect(amounts('Проводки без статьи')).toEqual(['5', '6'])
})

it('о неполном отчёте не говорит тем, кому неразмеченные статьи не видны', async () => {
  mockReport({ incomplete: true })
  renderApp(<PnlPage />)

  expect(await screen.findByText('Валовая прибыль')).toBeTruthy()
  expect(screen.queryByText('Отчёт неполный')).toBeNull()
})

it('ссылка на удалённый срез: текст сервера и возврат к отчёту по умолчанию', async () => {
  mockApi({
    'GET /api/pnl': (req) =>
      new URL(req.url).searchParams.has('snapshot')
        ? { status: 404, body: { message: 'Среза 1 нет' } }
        : { status: 200, body: report(['2026-01']) },
    'GET /api/snapshots': () => ({ status: 200, body: { items: [] } }),
  })
  const user = userEvent.setup()
  renderApp(<PnlPage />, '/pnl?snapshot=1')

  expect(await screen.findByText('Среза 1 нет')).toBeTruthy()
  await user.click(screen.getByRole('button', { name: 'Показать отчёт по умолчанию' }))
  expect(await screen.findByText('Валовая прибыль')).toBeTruthy()
})
