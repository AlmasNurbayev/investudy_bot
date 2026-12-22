import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, it } from 'vitest'

import { App } from './App'
import { admin, mockApi, renderApp } from './testing'

const unauthorized = { status: 401, body: { message: 'Нужен вход' } }

it('без сессии показывает вход, после входа — страницу, которую открывали', async () => {
  mockApi({
    'GET /api/me': () => unauthorized,
    'POST /api/auth/login': async (req) => {
      expect(await req.json()).toEqual({ login: 'admin', password: 'secret' })
      return { status: 200, body: admin }
    },
    'GET /api/admin/tokens': () => ({ status: 200, body: [] }),
    'GET /api/admin/users': () => ({ status: 200, body: [] }),
  })
  const user = userEvent.setup()
  renderApp(<App />, '/admin/tokens')

  await user.type(await screen.findByLabelText(/^Логин/), ' admin ')
  await user.type(screen.getByLabelText(/^Пароль/), 'secret')
  await user.click(screen.getByRole('button', { name: 'Войти' }))

  expect(await screen.findByText('Токенов пока нет')).toBeTruthy()
})

it('неверный пароль — текст сервера, форма остаётся', async () => {
  mockApi({
    'GET /api/me': () => unauthorized,
    'POST /api/auth/login': () => ({ status: 401, body: { message: 'Неверный логин или пароль' } }),
  })
  const user = userEvent.setup()
  renderApp(<App />)

  await user.type(await screen.findByLabelText(/^Логин/), 'admin')
  await user.type(screen.getByLabelText(/^Пароль/), 'x')
  await user.click(screen.getByRole('button', { name: 'Войти' }))

  expect(await screen.findByText('Неверный логин или пароль')).toBeTruthy()
  expect(screen.getByLabelText(/^Логин/)).toHaveProperty('value', 'admin')
})

it('не администратору раздел токенов недоступен и по прямой ссылке', async () => {
  mockApi({ 'GET /api/me': () => ({ status: 200, body: { ...admin, is_admin: false } }) })
  renderApp(<App />, '/admin/tokens')

  expect(await screen.findByText('Страница не найдена')).toBeTruthy()
  expect(screen.queryByRole('link', { name: 'Токены' })).toBeNull()
})

it('выход возвращает на экран входа', async () => {
  mockApi({
    'GET /api/me': () => ({ status: 200, body: admin }),
    'POST /api/auth/logout': () => ({ status: 204 }),
  })
  const user = userEvent.setup()
  renderApp(<App />)

  await user.click(await screen.findByRole('button', { name: 'Выйти' }))

  expect(await screen.findByRole('button', { name: 'Войти' })).toBeTruthy()
})

it('сессию отозвали — первый же запрос возвращает на вход', async () => {
  mockApi({
    'GET /api/me': () => ({ status: 200, body: admin }),
    'GET /api/admin/tokens': () => unauthorized,
    'GET /api/admin/users': () => unauthorized,
  })
  renderApp(<App />, '/admin/tokens')

  expect(await screen.findByRole('button', { name: 'Войти' })).toBeTruthy()
})
