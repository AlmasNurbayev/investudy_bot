import { cleanup, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, it } from 'vitest'

import type { Me, PnlReport } from '@/api'
import { admin, mockApi, renderApp } from '@/testing'

import DivisionPage from './DivisionPage'

const at = '2026-03-05T04:00:00Z'
const snapshot = { id: 4, taken_at: at, stale: false }
const divisions = [{ id: 2, name: 'ВИ' }, { id: 5, name: 'отдел продаж' }]
const head: Me = { id: 2, login: 'vika', role: 'division_head', is_admin: false, has_report: true, sees_unmapped: false, divisions: [divisions[1]!] }

const report: PnlReport = {
  snapshot,
  max_columns: 12,
  incomplete: false,
  columns: [
    { key: '2026-01', title: 'Январь', from: '2026-01-01', to: '2026-02-01', closed: true },
    { key: '2026-02', title: 'Февраль', from: '2026-02-01', to: '2026-03-01', closed: false },
  ],
  lines: [
    { code: '1.1', title: 'Выручка', kind: 'section', values: ['500.00', '600.00'], children: [{ dim: 'sub_item', id: 8, name: 'курсы', values: ['500.00', '600.00'] }] },
    { code: '1.3', title: 'Расходы', kind: 'section', values: ['-90.00', '-70.00'], children: [{ dim: 'sub_item', id: 7, name: 'аренда', values: ['-90.00', '-70.00'] }] },
  ],
  expenses: {
    lines: ['1.3'],
    total: ['90.00', '70.00'],
    largest: [{ id: 7, name: 'аренда', values: ['60.00', '40.00'] }, { name: '', values: ['20.00', '20.00'] }],
    others: { count: 3, values: ['10.00', '10.00'] },
  },
}

function open(path: string, me: Me, body: PnlReport = report) {
  const asked: string[] = []
  const log = (req: Request) => asked.push(decodeURIComponent(new URL(req.url).pathname.replace('/api/', '') + new URL(req.url).search))
  mockApi({
    'GET /api/pnl': (req) => (log(req), { status: 200, body }),
    'GET /api/dictionaries': (req) => (log(req), { status: 200, body: { snapshot, items: [], divisions } }),
    'GET /api/snapshots': () => ({ status: 200, body: { current_id: 4, items: [{ id: 4, taken_at: at, row_count: 10 }] } }),
    'GET /api/transactions': (req) => (log(req), { status: 200, body: { snapshot, from: '2026-02-01', to: '2026-03-01', items: [] } }),
  })
  renderApp(<DivisionPage me={me} />, path)
  return { asked, user: userEvent.setup() }
}

beforeEach(() => localStorage.clear())

it('руководитель видит своё подразделение без выбора, чужое из ссылки не берётся', async () => {
  const { asked } = open('/division?division=2', head)

  expect(await screen.findByRole('heading', { name: 'Подразделение: отдел продаж' })).toBeTruthy()
  // Раскрыто сразу.
  expect(await screen.findByRole('rowheader', { name: 'аренда' })).toBeTruthy()
  expect(screen.queryByRole('button', { name: /Подразделение/ })).toBeNull()
  expect(asked).toEqual(['pnl?grain=month&division=5'])
})

it('остальные выбирают подразделение; расшифровка суммы — только его', async () => {
  const { asked, user } = open('/division', admin)

  await screen.findByRole('rowheader', { name: 'курсы' })
  expect(asked).toEqual(['dictionaries?line=1', 'pnl?grain=month&division=2'])

  await user.click(screen.getByRole('button', { name: /ВИ Подразделение/ }))
  await user.click(await screen.findByRole('option', { name: 'отдел продаж' }))
  await waitFor(() => expect(asked.at(-1)).toBe('pnl?grain=month&division=5'))

  const cells = within((await screen.findByRole('rowheader', { name: 'аренда' })).closest('tr')!).getAllByRole('cell')
  await user.dblClick(cells[1]!)
  expect(await screen.findByRole('dialog', { name: 'отдел продаж → Расходы → аренда' })).toBeTruthy()
  await waitFor(() => expect(asked.at(-1)).toBe('transactions?line=1.3&division=5&sub_item=7&from=2026-02-01&to=2026-03-01&snapshot=4&limit=500'))
})

it('строки сворачиваются и разворачиваются все сразу', async () => {
  const { user } = open('/division?division=5', admin)

  await screen.findByRole('rowheader', { name: 'аренда' })
  await user.click(screen.getByRole('button', { name: 'Свернуть всё' }))
  expect(screen.queryByRole('rowheader', { name: 'аренда' })).toBeNull()
  await user.click(screen.getByRole('button', { name: /1.3/ }))
  expect(screen.getByRole('rowheader', { name: 'аренда' })).toBeTruthy()
  await user.click(screen.getByRole('button', { name: 'Раскрыть всё' }))
  expect(screen.getByRole('rowheader', { name: 'курсы' })).toBeTruthy()
})

it('диаграмма: разделы, подписи и незакрытый месяц; без расходов — сообщение', async () => {
  open('/division?division=5', admin)
  const chart = within(await screen.findByRole('region', { name: 'Расходы по подстатьям' }))
  expect(chart.getAllByRole('listitem').map((li) => li.textContent)).toEqual(['аренда', 'Без подстатьи', 'Остальные (3)'])
  expect(chart.getByText(/Вошли разделы: Расходы\. Ещё не закрыты: Фев 2026\./)).toBeTruthy()
})

it('расходов нет — вместо диаграммы сообщение', async () => {
  const zero = ['0.00', '0.00']
  open('/division?division=5', admin, { ...report, expenses: { lines: ['1.3'], total: zero, largest: [], others: { count: 0, values: zero } } })
  expect(await screen.findByText('Расходов за эти периоды нет')).toBeTruthy()
})

it('последний выбор помнит браузер, ссылка важнее и его не меняет', async () => {
  const first = open('/division', admin)
  await screen.findByRole('rowheader', { name: 'курсы' })
  await first.user.click(screen.getByRole('button', { name: /ВИ Подразделение/ }))
  await first.user.click(await screen.findByRole('option', { name: 'отдел продаж' }))
  cleanup()

  const link = open('/division?division=2', admin)
  await screen.findByRole('rowheader', { name: 'курсы' })
  expect(link.asked.at(-1)).toBe('pnl?grain=month&division=2')
  cleanup()

  const again = open('/division', admin)
  await screen.findByRole('rowheader', { name: 'курсы' })
  expect(again.asked).toEqual(['dictionaries?line=1', 'pnl?grain=month&division=5'])
  cleanup()

  // Запомненного в списке больше нет.
  localStorage.setItem('division.last', '99')
  const gone = open('/division', admin)
  await screen.findByRole('rowheader', { name: 'курсы' })
  expect(gone.asked.at(-1)).toBe('pnl?grain=month&division=2')
})

it('руководитель нескольких подразделений выбирает из своих', async () => {
  const { asked } = open('/division', { ...head, divisions })
  await screen.findByRole('rowheader', { name: 'курсы' })
  expect(screen.getByRole('button', { name: /ВИ Подразделение/ })).toBeTruthy()
  expect(asked).toEqual(['dictionaries?line=1', 'pnl?grain=month&division=2'])
})
