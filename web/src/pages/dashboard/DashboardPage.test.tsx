import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'

import type { Dashboard } from '@/api'
import { admin, mockApi, renderApp } from '@/testing'

import DashboardPage from './DashboardPage'

afterEach(() => {
  vi.useRealTimers()
})

const month = (n: number, title: string, closed = true, started = true) => ({ month: n, title, started, closed })
const year = (n: number, values: string[], total: string) => ({ year: n, values, total })

function mockDashboard(over: Partial<Dashboard> = {}) {
  const body: Dashboard = {
    snapshot: { id: 4, taken_at: '2026-03-10T07:00:00Z', stale: false },
    years: [2024, 2025, 2026].map((y) => ({ year: y, has_data: true })),
    months: [month(1, 'Янв'), month(2, 'Фев'), month(3, 'Мар', false)],
    total_months: 2,
    closing_days: 20,
    series: [
      {
        code: 'revenue',
        title: 'Выручка',
        years: [year(2024, ['11.00', '12.00', '13.00'], '23.00'), year(2025, ['120.00', '130.00', '140.00'], '250.00'), year(2026, ['100.50', '200.00', '5.00'], '300.50')],
      },
      {
        code: 'net_profit',
        title: 'Чистая прибыль',
        years: [year(2024, ['21.00', '22.00', '23.00'], '43.00'), year(2025, ['2.00', '3.00', '4.00'], '5.00'), year(2026, ['-7.00', '1.00', '0.00'], '-6.00')],
      },
    ],
    division_revenue: [{ month: '2026-03', title: 'Мар 2026', closed: false, total: '0.00', divisions: [] }],
    incomplete: false,
    ...over,
  }
  return mockApi({ 'GET /api/dashboard': () => ({ status: 200, body }) })
}

const cells = (name: string) =>
  within(screen.getByRole('row', { name: new RegExp(`^${name}`) }))
    .getAllByRole('cell')
    .map((c) => c.textContent)
const box = (name: string | RegExp) => screen.getByRole<HTMLInputElement>('checkbox', { name })
const checked = () => screen.getAllByRole<HTMLInputElement>('checkbox').map((c) => c.checked)

it('по умолчанию показывает два последних года: итоги и суммы по месяцам', async () => {
  mockDashboard()
  renderApp(<DashboardPage me={admin} />)

  const revenue = within(await screen.findByRole('region', { name: 'Выручка' }))
  expect(checked()).toEqual([false, true, true])
  expect(revenue.getByText('301')).toBeTruthy()
  expect(revenue.getByText(/за Янв–Фев 2025 \(2026 к 2025: \+20\s%\)/)).toBeTruthy()
  // От прибыли к убытку процент ничего не говорит.
  expect(within(screen.getByRole('region', { name: 'Чистая прибыль' })).queryByText(/%/)).toBeNull()

  expect(cells('Янв')).toEqual(['120', '101', '2', '−7'])
  expect(cells('Мар\\s*\\(не закрыт')).toEqual(['140', '5', '4', '0'])
  expect(cells('Итого Янв–Фев')).toEqual(['250', '301', '5', '−6'])
})

it('галочки меняют годы без нового запроса, последнюю снять нельзя', async () => {
  const api = mockDashboard()
  const user = userEvent.setup()
  renderApp(<DashboardPage me={admin} />)

  await user.click(await screen.findByRole('checkbox', { name: '2024' }))
  expect(cells('Янв')).toEqual(['11', '120', '101', '21', '2', '−7'])

  await user.click(box('2026'))
  await user.click(box('2025'))
  expect(cells('Янв')).toEqual(['11', '21'])
  // Март не закрыт только в 2026-м.
  expect(screen.queryByText(/не закрыт/)).toBeNull()

  expect(box('2024').disabled).toBe(true)
  await user.click(box('2024'))
  expect(checked()).toEqual([true, false, false])

  await user.click(box('2026'))
  expect(box('2024').disabled).toBe(false)
  expect(api).toHaveBeenCalledTimes(1)
})

it('год без данных недоступен, даже если он в ссылке', async () => {
  mockDashboard({ years: [{ year: 2024, has_data: false }, { year: 2025, has_data: true }, { year: 2026, has_data: true }] })
  renderApp(<DashboardPage me={admin} />, '/?years=2024,2025')

  expect((await screen.findByRole<HTMLInputElement>('checkbox', { name: '2024 — нет данных' })).disabled).toBe(true)
  expect(checked()).toEqual([false, true, false])
  expect(cells('Янв')).toEqual(['120', '2'])
})

it('месяц кончился, но не закрыт: в итоги не входит', async () => {
  mockDashboard({ months: [month(1, 'Янв'), month(2, 'Фев', false), month(3, 'Мар', false)], total_months: 1 })
  renderApp(<DashboardPage me={admin} />)

  expect((await screen.findAllByText('Фев, Мар 2026 — не закрыты')).length).toBe(2)
  expect(screen.getByText(/Итоги — за закрытые месяцы, Янв\. Месяц закрывается через 20 дн\./)).toBeTruthy()
  expect(cells('Фев\\s*\\(не закрыт')).toEqual(['130', '200', '3', '1'])
  expect(screen.getByRole('row', { name: /^Итого Янв / })).toBeTruthy()
})

it('пока прошлый декабрь не закрыт, объясняет, где новый год', async () => {
  // 1 января по Алматы, хотя в UTC ещё старый год.
  vi.useFakeTimers({ toFake: ['Date'], now: new Date('2026-12-31T20:00:00Z') })
  mockDashboard()
  const { unmount } = renderApp(<DashboardPage me={admin} />)
  expect(await screen.findByText(/2027 год появится здесь, когда закроется декабрь/)).toBeTruthy()
  unmount()

  vi.setSystemTime(new Date('2026-12-31T18:00:00Z'))
  renderApp(<DashboardPage me={admin} />)
  expect(await screen.findByText(/Итоги — за закрытые месяцы/)).toBeTruthy()
  expect(screen.queryByText(/появится здесь/)).toBeNull()
})

it('прошлые годы — целиком, у текущего будущие месяцы пустые, а не нулевые', async () => {
  mockDashboard({
    months: [month(1, 'Янв', false), month(2, 'Фев', false, false)],
    total_months: 0,
    series: [{ code: 'revenue', title: 'Выручка', years: [year(2025, ['10.00', '20.00'], '0.00'), year(2026, ['30.00'], '0.00')] }],
  })
  renderApp(<DashboardPage me={admin} />)

  expect(await screen.findByText('Янв 2026 — не закрыт')).toBeTruthy()
  expect(cells('Фев')).toEqual(['20', '—'])
  // О неначавшемся месяце «не закрыт» не говорится.
  expect(screen.getByRole('rowheader', { name: 'Фев' })).toBeTruthy()
})

it('без закрытых месяцев итогов нет', async () => {
  mockDashboard({ months: [month(1, 'Янв', false)], total_months: 0 })
  renderApp(<DashboardPage me={admin} />)

  expect(await screen.findByRole('region', { name: 'По месяцам' })).toBeTruthy()
  expect(screen.getByText(/Итоги появятся, когда закроется январь\./)).toBeTruthy()
  expect(screen.queryByText(/Итого|2026 к 2025/)).toBeNull()
})

it('о неполных цифрах говорит только тем, кто видит неразмеченные статьи', async () => {
  mockDashboard({ incomplete: true })
  const { unmount } = renderApp(<DashboardPage me={admin} />)
  expect(await screen.findByText('Цифры неполные')).toBeTruthy()
  unmount()

  renderApp(<DashboardPage me={{ ...admin, role: 'coo', is_admin: false, sees_unmapped: false }} />)
  expect(await screen.findByRole('region', { name: 'Выручка' })).toBeTruthy()
  expect(screen.queryByText('Цифры неполные')).toBeNull()
})

it('ошибка — текст сервера и повтор', async () => {
  mockApi({ 'GET /api/dashboard': () => ({ status: 404, body: { message: 'Данных ещё нет' } }) })
  renderApp(<DashboardPage me={admin} />)

  expect(await screen.findByText('Данных ещё нет')).toBeTruthy()
  expect(screen.getByRole('button', { name: 'Повторить' })).toBeTruthy()
})

const table = () => within(screen.getByRole('table', { name: 'Выручка подразделений' }))
const divisions = () => table().getAllByRole('row').slice(1).map((r) => r.textContent?.replaceAll('\u00a0', ' '))
const color = (name: string) => table().getByText(name).className

it('выручка подразделений: доли, минус — без доли, пропуск назван', async () => {
  mockDashboard({
    division_revenue: [
      {
        month: '2026-03',
        title: 'Мар 2026',
        closed: false,
        total: '970.40',
        divisions: [{ id: 7, name: 'ВИ', sum: '662.00' }, { id: 3, name: 'Школа', sum: '333.40' }, { name: '', sum: '4.60' }, { id: 5, name: 'отдел продаж', sum: '-29.60' }],
      },
    ],
  })
  renderApp(<DashboardPage me={admin} />)

  await screen.findByRole('region', { name: 'Выручка подразделений' })
  expect(divisions()).toEqual(['ВИ66266,2 %', 'Школа33333,3 %', 'Без подразделения50,5 %', 'отдел продаж−30—', 'Итого970—'])
  expect(screen.getByText(/доли посчитаны без него/)).toBeTruthy()
})

const revenue = (key: string, title: string, closed: boolean, ...sums: [number, string][]) => ({
  month: key, title, closed, total: '100.00', divisions: sums.map(([id, sum]) => ({ id, name: `отдел ${id}`, sum })),
})
const months = [
  revenue('2026-01', 'Янв 2026', true),
  revenue('2026-02', 'Фев 2026', false, [3, '75.00'], [1, '25.00']),
  revenue('2026-03', 'Мар 2026', false, [3, '100.00']),
]

it('месяц выручки выбирается, по умолчанию — текущий; цвет подразделения не меняется', async () => {
  const api = mockDashboard({ division_revenue: months })
  const user = userEvent.setup()
  renderApp(<DashboardPage me={admin} />, '/?years=2026')

  expect(await screen.findByText(/Месяц ещё идёт/)).toBeTruthy()
  expect(divisions()).toEqual(['отдел 3100100,0 %', 'Итого100100 %'])
  const before = color('отдел 3')

  await user.click(screen.getByRole('button', { name: /Мар 2026 Месяц/ }))
  expect(screen.getAllByRole('option').map((o) => o.textContent)).toEqual(['Мар 2026', 'Фев 2026', 'Янв 2026'])
  await user.click(screen.getByRole('option', { name: 'Фев 2026' }))

  expect(divisions()).toEqual(['отдел 37575,0 %', 'отдел 12525,0 %', 'Итого100100 %'])
  expect(color('отдел 3')).toBe(before)
  expect(color('отдел 1')).not.toBe(before)
  expect(screen.getByText(/Месяц не закрыт/)).toBeTruthy()
  // Годы — отдельный выбор, и новый запрос не нужен.
  expect(checked()).toEqual([false, false, true])
  expect(api).toHaveBeenCalledTimes(1)
})

it('месяц из ссылки; устаревшая ссылка показывает текущий', async () => {
  mockDashboard({ division_revenue: months })
  const { unmount } = renderApp(<DashboardPage me={admin} />, '/?month=2026-01')
  expect(await screen.findByText('Выручки за этот месяц нет')).toBeTruthy()
  expect(screen.queryByText(/Месяц (ещё идёт|не закрыт:)/)).toBeNull()
  unmount()

  renderApp(<DashboardPage me={admin} />, '/?month=2020-01')
  expect(await screen.findByRole('button', { name: /Мар 2026 Месяц/ })).toBeTruthy()
})

it('в начале месяца выручки ещё нет', async () => {
  mockDashboard()
  renderApp(<DashboardPage me={admin} />)
  expect(await screen.findByText('Выручки за этот месяц ещё нет')).toBeTruthy()
})
