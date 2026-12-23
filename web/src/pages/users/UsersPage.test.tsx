import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, it } from 'vitest'

import type { User } from '@/api'
import { App } from '@/App'
import { admin, mockApi, renderApp, type Reply } from '@/testing'
import { Toaster } from '@/ui/Toaster'

const at = '2026-12-01T05:00:00Z'
const adminUser: User = { id: 1, login: 'admin', role: 'cfo', divisions: [], is_admin: true, has_password: true, created_at: at, updated_at: at }
const head: User = {
  id: 2, login: 'head', username: 'Айгуль', telegram_id: 77, role: 'division_head', divisions: [{ id: 5, name: 'Школа' }],
  is_admin: false, has_password: true, created_at: at, updated_at: at,
}

/** Открывает раздел; users — «база», которую тест может менять между запросами. */
function open(users: User[], routes: Record<string, (req: Request) => Reply | Promise<Reply>> = {}) {
  mockApi({
    'GET /api/me': () => ({ status: 200, body: admin }),
    'GET /api/admin/users': () => ({ status: 200, body: users }),
    'GET /api/admin/divisions': () => ({ status: 200, body: [{ id: 5, name: 'Школа' }, { id: 6, name: 'Сад' }] }),
    ...routes,
  })
  renderApp(
    <>
      <App />
      <Toaster />
    </>,
    '/admin/users',
  )
  return userEvent.setup()
}

const row = async (name: string) => within((await screen.findByText(name, { selector: 'td' })).closest('tr')!)

it('список: подразделение, статус доступа; заблокировать себя нельзя', async () => {
  open([adminUser, head, { ...head, id: 3, login: 'old', blocked_at: at }])

  const h = await row('head')
  expect(h.getByText('Школа')).toBeTruthy()
  expect(h.getByText('Открыт')).toBeTruthy()
  expect(h.getByRole('button', { name: 'Заблокировать' })).toBeTruthy()

  expect((await row('old')).getByRole('button', { name: 'Разблокировать' })).toBeTruthy()
  expect((await row('admin')).queryByRole('button', { name: 'Заблокировать' })).toBeNull()
})

it('создание: подразделение спрашивается только у руководителя отдела', async () => {
  let sent: unknown
  const user = open([adminUser], {
    'POST /api/admin/users': async (req) => {
      sent = await req.json()
      return { status: 201, body: head }
    },
  })

  await user.click(await screen.findByRole('button', { name: 'Добавить' }))
  await user.click(screen.getByRole('button', { name: 'Создать' }))
  expect(await screen.findByText('Нужен логин или Telegram-id, иначе войти некуда')).toBeTruthy()
  expect(screen.getByText('Роль не выбрана')).toBeTruthy()
  expect(sent).toBeUndefined()

  await user.type(screen.getByLabelText(/^Логин/), 'head')
  await user.type(screen.getByLabelText(/^Пароль/), 'long-password')
  expect(screen.queryByRole('button', { name: /Подразделение/ })).toBeNull()
  await user.click(screen.getByRole('button', { name: /^Выберите роль/ }))
  await user.click(screen.getByRole('option', { name: 'Руководитель отдела' }))
  await user.click(screen.getByRole('button', { name: /^Выберите подразделения/ }))
  await user.click(screen.getByRole('option', { name: 'Сад' }))
  await user.click(screen.getByRole('option', { name: 'Школа' }))
  await user.keyboard('{Escape}')
  await user.click(screen.getByRole('button', { name: 'Создать' }))

  await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
  expect(sent).toEqual({
    login: 'head', password: 'long-password', username: null, telegram_id: null,
    role: 'division_head', division_ids: [6, 5], is_admin: false, blocked: false,
  })
})

it('правка: смена роли убирает подразделение и не снимает чужую блокировку', async () => {
  let sent: unknown
  const users = [adminUser, head]
  const user = open(users, {
    'PUT /api/admin/users/2': async (req) => {
      sent = await req.json()
      return { status: 200, body: head }
    },
  })

  await user.click((await row('head')).getByRole('button', { name: 'Изменить' }))
  // Пока форма открыта, пользователя заблокировал другой администратор.
  users[1] = { ...head, blocked_at: at }
  await user.click(screen.getByRole('button', { name: /^Руководитель отдела/ }))
  await user.click(screen.getByRole('option', { name: 'Коммерческий директор' }))
  await user.click(screen.getByRole('button', { name: 'Сохранить' }))

  await waitFor(() =>
    expect(sent).toEqual({
      login: 'head', username: 'Айгуль', telegram_id: 77, role: 'cco', division_ids: [], is_admin: false, blocked: true,
    }),
  )
})

it('занятый логин — текст сервера, форма остаётся', async () => {
  const user = open([adminUser, head], {
    'PUT /api/admin/users/2': () => ({ status: 409, body: { message: 'Логин или Telegram-id уже заняты другим пользователем' } }),
  })

  await user.click((await row('head')).getByRole('button', { name: 'Изменить' }))
  await user.click(screen.getByRole('button', { name: 'Сохранить' }))
  expect(await screen.findByText(/уже заняты/)).toBeTruthy()
  expect(screen.getByLabelText(/^Логин/)).toHaveProperty('value', 'head')
})

it('блокировка — после подтверждения, меняет только её; отказ сервера виден с причиной', async () => {
  let sent: unknown
  const user = open([adminUser, head], {
    'PUT /api/admin/users/2': async (req) => {
      sent = await req.json()
      return { status: 400, body: { message: 'Проверьте данные', problems: ['это последний администратор'] } }
    },
  })

  await user.click((await row('head')).getByRole('button', { name: 'Заблокировать' }))
  expect(sent).toBeUndefined()
  await user.click(screen.getByRole('button', { name: 'Да' }))

  expect(await screen.findByText('Проверьте данные: это последний администратор')).toBeTruthy()
  expect(sent).toMatchObject({ login: 'head', role: 'division_head', division_ids: [5], blocked: true })
})

it('смена своего пароля возвращает на вход: сервер погасил и эту сессию', async () => {
  let sent: unknown
  const user = open([adminUser], {
    'PUT /api/admin/users/1/password': async (req) => {
      sent = await req.json()
      return { status: 204 }
    },
  })

  await user.click((await row('admin')).getByRole('button', { name: 'Пароль' }))
  await user.type(screen.getByLabelText(/^Пароль/), 'new-password-1')
  await user.click(screen.getByRole('button', { name: 'Сменить пароль' }))

  expect(await screen.findByRole('button', { name: 'Войти' })).toBeTruthy()
  expect(sent).toEqual({ password: 'new-password-1' })
})
