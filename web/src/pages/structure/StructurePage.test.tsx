import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, it } from 'vitest'

import type { PnlStructure, PnlStructureDraft, PnlStructurePreview } from '@/api'
import { App } from '@/App'
import { admin, mockApi, renderApp, type Reply } from '@/testing'
import { Toaster } from '@/ui/Toaster'

const structure: PnlStructure = {
  version: 'v1',
  locked: ['1', '1.1'],
  lines: [
    { id: 1, code: '1.1', title: 'Выручка', kind: 'section', expand: ['division'] },
    { id: 2, code: '1', title: 'Валовая прибыль', kind: 'total', expand: [] },
    { id: 3, code: '2', title: 'Админ', kind: 'section', expand: ['division', 'sub_item'] },
  ],
  items: [
    { name: 'админ. расходы', status: 'section', section: '2' },
    { name: 'доходы', status: 'section', section: '1.1' },
    { name: 'новая', status: 'unmapped' },
    { name: 'перевод', status: 'excluded' },
  ],
}

const preview: PnlStructurePreview = {
  has_figures: true, limited: false, years: [2025, 2026],
  lines: [
    { code: '1.1', title: 'Выручка', kind: 'section', status: 'same', before: ['5.00', '100.00'], after: ['5.00', '107.00'] },
    { code: '3', title: 'Прежняя', kind: 'section', status: 'same', before: ['1.00', '1.00'], after: ['1.00', '1.00'] },
  ],
  unmapped_before: ['0.00', '7.00'], unmapped_after: ['0.00', '0.00'],
  access: [{ role: 'division_head', opened: ['новая'], closed: [] }],
}

function open(routes: Record<string, (body: PnlStructureDraft) => Reply> = {}) {
  const sent: PnlStructureDraft[] = []
  const record = (reply: (body: PnlStructureDraft) => Reply) => async (req: Request) => {
    const body = await req.json()
    sent.push(body)
    return reply(body)
  }
  mockApi({
    'GET /api/me': () => ({ status: 200, body: admin }),
    'GET /api/admin/pnl-structure': () => ({ status: 200, body: structure }),
    'POST /api/admin/pnl-structure/preview': record(routes.preview ?? (() => ({ status: 200, body: preview }))),
    'PUT /api/admin/pnl-structure': record(routes.save ?? ((b) => ({ status: 200, body: { ...structure, ...b, version: 'v2' } }))),
  })
  renderApp(
    <>
      <App />
      <Toaster />
    </>,
    '/admin/pnl-structure',
  )
  return { sent, user: userEvent.setup() }
}

const button = (name: string) => screen.getByRole('button', { name })

async function choose(user: ReturnType<typeof userEvent.setup>, select: RegExp, option: string) {
  await user.click(await screen.findByRole('button', { name: select }))
  await user.click(screen.getByRole('option', { name: option }))
}

it('сохранить можно только показанное: правка после предпросмотра требует его заново', async () => {
  const { sent, user } = open()
  expect(await screen.findByText(/Их суммы не входят в отчёт: новая/)).toBeTruthy()
  expect(screen.queryByRole('button', { name: 'Показать изменения' })).toBeNull()

  await choose(user, /Раздел статьи новая/, '1.1 Выручка')
  expect(screen.queryByRole('button', { name: 'Сохранить' })).toBeNull()
  await user.click(button('Показать изменения'))

  const table = within(await screen.findByRole('table', { name: 'Изменения в отчёте' }))
  expect(table.getByText(/1\.1 Выручка/)).toBeTruthy()
  expect(table.getByText('107')).toBeTruthy()
  expect(table.queryByText(/Прежняя/)).toBeNull()
  expect(screen.getByText('Руководитель отдела начнёт видеть статьи: новая')).toBeTruthy()

  await user.type(screen.getByLabelText('Название: 2'), '!')
  expect(screen.queryByRole('button', { name: 'Сохранить' })).toBeNull()
  await user.click(button('Показать изменения'))
  await user.click(await screen.findByRole('button', { name: 'Сохранить' }))

  expect(await screen.findByText('Структура сохранена')).toBeTruthy()
  expect(await screen.findByText('Пока ничего не изменено.')).toBeTruthy()
  expect(sent).toHaveLength(3)
  expect(sent[2]).toEqual({
    version: 'v1',
    lines: [structure.lines[0], structure.lines[1], { ...structure.lines[2], title: 'Админ!' }],
    items: [structure.items[0], structure.items[1], { name: 'новая', status: 'section', section: '1.1' }, structure.items[3]],
  })
})

it('защищённую строку не удалить, номер не сменить; статьи удалённого раздела видны', async () => {
  const { user } = open()
  expect((await screen.findByRole('button', { name: 'Удалить: Выручка' })).hasAttribute('disabled')).toBe(true)
  expect(screen.queryByLabelText('Номер: Выручка')).toBeNull()

  await user.click(button('Удалить: Админ'))
  expect(screen.getByText(/Их суммы не входят в отчёт: админ\. расходы, новая/)).toBeTruthy()

  await user.click(button('Отменить правки'))
  expect(screen.getByLabelText('Название: 2')).toBeTruthy()
})

it('номер меняется вместе со статьями, новая строка встаёт под выбранной', async () => {
  const { sent, user } = open()
  // На полпути номер совпадает с защищённым — поле остаётся полем.
  await user.clear(await screen.findByLabelText('Номер: Админ'))
  await user.type(screen.getByLabelText('Номер: Админ'), '1.5')
  await choose(user, /Новая строка после/, '1.1 Выручка')
  await user.click(button('Добавить раздел'))
  await user.click(button('Ниже: новая строка'))
  await user.click(button('Показать изменения'))

  await waitFor(() => expect(sent).toHaveLength(1))
  expect(sent[0]!.lines.map((l) => l.code)).toEqual(['1.1', '1', '', '1.5'])
  expect(sent[0]!.items[0]).toEqual({ name: 'админ. расходы', status: 'section', section: '1.5' })
})

it('ошибки сервера видны, правка остаётся на экране', async () => {
  const { user } = open({ preview: () => ({ status: 409, body: { message: 'Структуру изменил другой администратор' } }) })
  await user.type(await screen.findByLabelText('Название: 2'), '!')
  await user.click(button('Показать изменения'))
  expect(await screen.findByText('Структуру изменил другой администратор')).toBeTruthy()
  expect(screen.getByLabelText<HTMLInputElement>('Название: 2').value).toBe('Админ!')
})

it('статьи — в порядке отчёта, выбор раздела строку не переставляет', async () => {
  const { user } = open()
  const names = () => within(screen.getByRole('table', { name: 'Статьи по разделам' })).getAllByRole('rowheader').map((c) => c.textContent)
  await screen.findByText('Статьи')
  const order = ['новая', 'доходы', 'админ. расходы', 'перевод']
  expect(names()).toEqual(order)
  await choose(user, /Раздел статьи новая/, 'Исключена из отчёта')
  expect(names()).toEqual(order)
})
