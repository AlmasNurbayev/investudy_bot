import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, it } from 'vitest'

import type { Token, User } from '@/api'
import { mockApi, renderApp } from '@/testing'

import TokensPage from './TokensPage'

const at = '2026-12-01T05:00:00Z'
const users: User[] = [
  { id: 1, login: 'admin', role: 'cfo', divisions: [], is_admin: true, created_at: at, updated_at: at },
  { id: 2, login: 'crm', role: 'coo', divisions: [], is_admin: false, created_at: at, updated_at: at },
  { id: 3, login: 'old', role: 'coo', divisions: [], is_admin: false, blocked_at: at, created_at: at, updated_at: at },
]
const crm: Token = { id: 7, name: 'CRM', user: { id: 2, name: 'crm' }, created_by: 1, created_at: at }

it('показывает токены: кто выпустил, статус; отозванный остаётся, но без кнопки отзыва', async () => {
  mockApi({
    'GET /api/admin/tokens': () => ({ status: 200, body: [crm, { ...crm, id: 8, name: 'Старый', revoked_at: at }] }),
    'GET /api/admin/users': () => ({ status: 200, body: users }),
  })
  renderApp(<TokensPage />)

  const active = within((await screen.findByText('CRM')).closest('tr')!)
  expect(active.getByText('Действует')).toBeTruthy()
  expect(active.getByText('admin')).toBeTruthy()
  expect(active.getByText('Бессрочный')).toBeTruthy()

  const revoked = within(screen.getByText('Старый').closest('tr')!)
  expect(revoked.getByText('Отозван')).toBeTruthy()
  expect(revoked.queryByRole('button')).toBeNull()
})

it('выпуск: токен показан один раз, окно не закрывается по Esc', async () => {
  let sent: unknown
  const list: Token[] = []
  mockApi({
    'GET /api/admin/tokens': () => ({ status: 200, body: list }),
    'GET /api/admin/users': () => ({ status: 200, body: users }),
    'POST /api/admin/tokens': async (req) => {
      sent = await req.json()
      list.push(crm)
      return { status: 201, body: { token: 'inv_secret', info: crm } }
    },
  })
  const user = userEvent.setup()
  renderApp(<TokensPage />)

  await user.click(await screen.findByRole('button', { name: 'Выпустить токен' }))
  await user.type(screen.getByLabelText(/^Имя/), 'CRM')
  await user.click(screen.getByRole('button', { name: /Пользователь/ }))
  expect(screen.queryByRole('option', { name: /old/ })).toBeNull()
  await user.click(screen.getByRole('option', { name: 'crm — Операционный директор' }))
  await user.click(screen.getByRole('button', { name: 'Выпустить' }))

  expect(await screen.findByText('inv_secret')).toBeTruthy()
  expect(sent).toEqual({ name: 'CRM', user_id: 2, expires_at: null })

  await user.keyboard('{Escape}')
  expect(screen.getByText('inv_secret')).toBeTruthy()

  await user.click(screen.getByRole('button', { name: 'Готово' }))
  expect(screen.queryByText('inv_secret')).toBeNull()
  expect(await screen.findByText('CRM')).toBeTruthy()
})

it('пустая форма не уходит на сервер, нарушения с сервера видны списком', async () => {
  const fetch = mockApi({
    'GET /api/admin/tokens': () => ({ status: 200, body: [] }),
    'GET /api/admin/users': () => ({ status: 200, body: users }),
    'POST /api/admin/tokens': () => ({
      status: 400,
      body: { message: 'Проверьте данные токена', problems: ['пользователь заблокирован: токен не заработал бы'] },
    }),
  })
  const user = userEvent.setup()
  renderApp(<TokensPage />)

  await user.click(await screen.findByRole('button', { name: 'Выпустить токен' }))
  await user.click(screen.getByRole('button', { name: 'Выпустить' }))
  expect(await screen.findByText('Пользователь не выбран')).toBeTruthy()
  expect(fetch).toHaveBeenCalledTimes(2)

  await user.type(screen.getByLabelText(/^Имя/), 'CRM')
  await user.click(screen.getByRole('button', { name: /Пользователь/ }))
  await user.click(screen.getByRole('option', { name: /^crm/ }))
  await user.click(screen.getByRole('button', { name: 'Выпустить' }))
  expect(await screen.findByText(/пользователь заблокирован/)).toBeTruthy()
})

it('отзыв — только после подтверждения', async () => {
  let token = crm
  const fetch = mockApi({
    'GET /api/admin/tokens': () => ({ status: 200, body: [token] }),
    'GET /api/admin/users': () => ({ status: 200, body: users }),
    'DELETE /api/admin/tokens/7': () => {
      token = { ...crm, revoked_at: at }
      return { status: 204 }
    },
  })
  const user = userEvent.setup()
  renderApp(<TokensPage />)

  await user.click(await screen.findByRole('button', { name: 'Отозвать' }))
  expect(fetch).toHaveBeenCalledTimes(2)
  await user.click(screen.getByRole('button', { name: 'Да' }))

  await waitFor(() => expect(screen.getByText('Отозван')).toBeTruthy())
})
