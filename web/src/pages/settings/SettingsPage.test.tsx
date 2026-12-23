import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, it } from 'vitest'

import type { Settings } from '@/api'
import { App } from '@/App'
import { admin, mockApi, renderApp, type Reply } from '@/testing'
import { Toaster } from '@/ui/Toaster'

const settings: Settings = {
  closing_days: 20,
  pnl: { default_months: 6, max_columns: 12 },
  auth: { session_ttl_days: 90, login_max_failures: 5, login_window_minutes: 15, min_password_length: 10 },
  items: [{ name: 'доходы', excluded: false }, { name: 'займы', excluded: false }, { name: 'перевод', excluded: true }],
}

/** Открывает страницу; save отвечает на сохранение, отправленные тела — в sent. */
function open(save: (body: Record<string, unknown>) => Reply = (body) => ({ status: 200, body: { ...settings, ...body } }), me = admin) {
  const sent: unknown[] = []
  mockApi({
    'GET /api/me': () => ({ status: 200, body: me }),
    'GET /api/admin/settings': () => ({ status: 200, body: settings }),
    'PATCH /api/admin/settings': async (req) => {
      const body = await req.json()
      sent.push(body)
      return save(body)
    },
  })
  renderApp(
    <>
      <App />
      <Toaster />
    </>,
    '/admin/settings',
  )
  return { sent, user: userEvent.setup() }
}

const section = async (name: string) => within(await screen.findByRole('form', { name }))

it('сохраняет только свой блок, правка соседнего остаётся на экране', async () => {
  const { sent, user } = open()
  const pnl = await section('Отчёт ОПиУ')
  await user.clear(pnl.getByLabelText('Колонок не больше'))
  await user.type(pnl.getByLabelText('Колонок не больше'), '18')

  const periods = await section('Закрытие периода')
  const days = periods.getByLabelText<HTMLInputElement>('Срок закрытия, дней')
  expect(days.value).toBe('20')
  await user.clear(days)
  await user.type(days, '15')
  await user.click(periods.getByRole('button', { name: 'Сохранить' }))

  expect(await screen.findByText('Сохранено: Закрытие периода')).toBeTruthy()
  expect(sent).toEqual([{ closing_days: 15 }])
  expect(days.value).toBe('15')
  expect(pnl.getByLabelText<HTMLInputElement>('Колонок не больше').value).toBe('18')
})

it('не число не отправляется, нарушения сервера видны в своём блоке', async () => {
  const { sent, user } = open(() => ({ status: 400, body: { message: 'Проверьте настройки', problems: ['Срок сессии, дней: допустимо от 1 до 365'] } }))
  const auth = await section('Вход на сайт')
  const ttl = auth.getByLabelText('Срок сессии, дней')

  await user.clear(ttl)
  await user.click(auth.getByRole('button', { name: 'Сохранить' }))
  expect(await auth.findByText('Целое число')).toBeTruthy()
  expect(sent).toEqual([])

  await user.type(ttl, '900')
  await user.click(auth.getByRole('button', { name: 'Сохранить' }))
  expect(await auth.findByText('Срок сессии, дней: допустимо от 1 до 365')).toBeTruthy()
  expect(sent).toEqual([{ auth: { ...settings.auth, session_ttl_days: 900 } }])
})

it('статьи вне сводки шлются списком целиком, снять можно и последнюю', async () => {
  const { sent, user } = open(() => ({ status: 200, body: settings }))
  const bot = await section('Сводка бота')
  const save = bot.getByRole('button', { name: 'Сохранить' })

  await user.click(bot.getByRole('checkbox', { name: 'займы' }))
  await user.click(save)
  await waitFor(() => expect(sent).toHaveLength(1))
  await user.click(bot.getByRole('checkbox', { name: 'займы' }))
  await user.click(bot.getByRole('checkbox', { name: 'перевод' }))
  await user.click(save)
  await waitFor(() => expect(sent).toHaveLength(2))
  expect(sent).toEqual([{ excluded_items: ['перевод', 'займы'] }, { excluded_items: [] }])
})

it('без прав администратора раздела нет', async () => {
  open(undefined, { ...admin, is_admin: false })
  expect(await screen.findByText('Страница не найдена')).toBeTruthy()
  expect(screen.queryByRole('link', { name: 'Настройки' })).toBeNull()
})
