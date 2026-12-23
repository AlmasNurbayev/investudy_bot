import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, it, vi } from 'vitest'

import type { Dictionaries, Me, Transaction } from '@/api'
import { saveFile } from '@/download'
import { admin, mockApi, renderApp, type Reply } from '@/testing'

import TransactionsPage from './TransactionsPage'

vi.mock('@/download', () => ({ saveFile: vi.fn<(file: Blob, name: string) => void>() }))

const snapshot = { id: 4, taken_at: '2026-03-05T04:00:00Z', stale: false }
const dictionaries: Dictionaries = {
  snapshot,
  items: [
    { id: 3, name: 'доходы', sub_items: [{ id: 31, name: 'курсы' }] },
    { id: 5, name: 'произв. расходы', sub_items: [{ id: 51, name: 'аренда' }] },
  ],
  divisions: [{ id: 7, name: 'Школа' }, { id: 8, name: 'ВИ' }],
}
const tx = (id: number): Transaction => ({
  id, period: '2026-02-01', date: '2026-02-17', sum_dash: '-1234.50', sender: `ИП ${id}`, item: { id: 5, name: 'произв. расходы' }, ex_rate: '450.50000000',
})

function open(path: string, { me = admin, dicts = dictionaries, rows = [tx(1)], file }: { me?: Me; dicts?: Dictionaries; rows?: Transaction[]; file?: (query: string) => Reply } = {}) {
  const sent: string[] = []
  mockApi({
    'GET /api/transactions': (req) => {
      const { searchParams } = new URL(req.url)
      sent.push(decodeURIComponent(searchParams.toString()))
      const page = { snapshot, from: '2026-02-01', to: '2026-03-01' }
      return searchParams.has('cursor')
        ? { status: 200, body: { ...page, items: [tx(2)] } }
        : { status: 200, body: { ...page, items: rows, total: { count: rows.length && 1002, sum_dash: '-2469.00' }, next_cursor: rows.length ? 'next' : undefined } }
    },
    'GET /api/dictionaries': () => ({ status: 200, body: dicts }),
    'GET /api/transactions/export': (req) => file!(decodeURIComponent(new URL(req.url).search)),
    'GET /api/snapshots': () => ({ status: 200, body: { items: [{ id: 4, taken_at: snapshot.taken_at, row_count: 10 }] } }),
  })
  renderApp(<TransactionsPage me={me} />, path)
  return { sent, user: userEvent.setup() }
}

const headers = () => screen.getAllByRole('columnheader').map((h) => h.textContent)
const plain = (s: string | null) => s?.replaceAll('\u00a0', ' ')

beforeEach(() => localStorage.clear())

it('итог — по всем проводкам, строки догружаются', async () => {
  const { sent, user } = open('/transactions?from=2026-02')

  expect(await screen.findByText('ИП 1')).toBeTruthy()
  expect(sent).toEqual(['from=2026-02-01&to=2026-03-01&limit=500'])
  expect(plain(screen.getByText(/Проводок:/).textContent)).toBe('Проводок: 1 002 на сумму −2 469,00 · показаны первые 1')

  await user.click(screen.getByRole('button', { name: 'Показать ещё' }))
  expect(await screen.findByText('ИП 2')).toBeTruthy()
  expect(sent[1]).toMatch(/cursor=next$/)
  expect(screen.queryByRole('button', { name: 'Показать ещё' })).toBeNull()
})

it('статьи выбираются по нескольку с поиском; чужая подстатья снимается', async () => {
  const { sent, user } = open('/transactions?from=2026-02&item=3&sub_item=31,0')

  await user.click(await screen.findByRole('button', { name: /доходы Статья/ }))
  await user.keyboard('расх')
  expect(screen.getAllByRole('option').map((o) => o.textContent)).toEqual(['произв. расходы'])
  await user.click(screen.getByRole('option', { name: 'произв. расходы' }))
  await waitFor(() => expect(sent.at(-1)).toMatch('item=3,5&sub_item=31,0'))

  await user.clear(screen.getByRole('searchbox'))
  await user.click(await screen.findByRole('option', { name: 'доходы' }))
  await waitFor(() => expect(sent.at(-1)).toMatch(/&item=5&sub_item=0&/))
  await user.keyboard('{Escape}')

  await user.click(screen.getByRole('button', { name: 'Сбросить отборы' }))
  await waitFor(() => expect(sent.at(-1)).not.toMatch('item'))
})

it('начало позже конца сдвигает и конец', async () => {
  const { sent, user } = open('/transactions?from=2026-01&to=2026-02')

  await user.click(await screen.findByRole('button', { name: /С месяца/ }))
  await user.click(await screen.findByRole('option', { name: 'Май 2026' }))
  await waitFor(() => expect(sent.at(-1)).toMatch('from=2026-05-01&to=2026-06-01'))
})

it('набор колонок запоминается', async () => {
  const { user } = open('/transactions?from=2026-02')
  await screen.findByText('ИП 1')
  expect(headers()).not.toContain('Курс')

  await user.click(screen.getByRole('button', { name: 'Колонки' }))
  await user.click(screen.getByRole('checkbox', { name: 'Курс' }))
  await user.click(screen.getByRole('checkbox', { name: 'Контрагент' }))
  await user.keyboard('{Escape}')
  expect(headers()).toContain('Курс')
  expect(headers()).not.toContain('Контрагент')
  expect(screen.getByText('450,5')).toBeTruthy()
  expect(JSON.parse(localStorage.getItem('transactions.columns')!)).toContain('ex_rate')

  await user.click(screen.getByRole('button', { name: 'Колонки' }))
  await user.click(screen.getByRole('button', { name: 'Вернуть обычный набор' }))
  await user.keyboard('{Escape}')
  expect(headers()).toContain('Контрагент')
})

it('руководителю отдела не предлагаются отборы, которые всегда пусты', async () => {
  const head: Me = { ...admin, role: 'division_head', is_admin: false, sees_unmapped: false }
  const { user } = open('/transactions?from=2026-02', { me: head, dicts: { ...dictionaries, divisions: [{ id: 7, name: 'Школа' }] }, rows: [] })

  expect(await screen.findByText('Проводок по этим отборам нет')).toBeTruthy()
  await user.click(await screen.findByRole('button', { name: /Статья/ }))
  const list = within(await screen.findByRole('listbox'))
  expect(list.getAllByRole('option').map((o) => o.textContent)).toEqual(['доходы', 'произв. расходы'])
  await user.keyboard('{Escape}')
  expect(screen.queryByRole('button', { name: /Подразделение/ })).toBeNull()
  expect(screen.queryByRole('button', { name: 'Только кривые данные' })).toBeNull()
})

it('руководителю нескольких отделов — выбор из своих, без «Не заполнено»', async () => {
  const head: Me = { ...admin, role: 'division_head', is_admin: false, sees_unmapped: false, divisions: dictionaries.divisions }
  const { user } = open('/transactions?from=2026-02', { me: head })

  await user.click(await screen.findByRole('button', { name: /Подразделение/ }))
  const list = within(await screen.findByRole('listbox'))
  expect(list.getAllByRole('option').map((o) => o.textContent)).toEqual(['Школа', 'ВИ'])
})

it('«Только кривые данные»: пропуски помечены, их колонки видны при любом наборе', async () => {
  localStorage.setItem('transactions.columns', '["sum_dash","sender"]')
  const { sent, user } = open('/transactions?from=2026-02', { rows: [{ ...tx(1), period: undefined, sum_dash: '0.00' }] })
  await screen.findByText('ИП 1')
  expect(headers()).toEqual(['Сумма', 'Контрагент'])

  const toggle = screen.getByRole('button', { name: 'Только кривые данные' })
  await user.click(toggle)
  await waitFor(() => expect(sent.at(-1)).toMatch(/gaps=true/))
  expect(toggle.getAttribute('aria-pressed')).toBe('true')
  expect(headers()).toEqual(['Дата', 'Период', 'Сумма', 'Подразделение', 'Контрагент'])
  expect(screen.getAllByRole('cell').map((c) => c.textContent)).toEqual(['17.02.2026', 'не заполнено', '0,00', 'не заполнено', 'ИП 1'])

  await user.click(toggle)
  await waitFor(() => expect(sent.at(-1)).not.toMatch(/gaps/))
})

it('файл — с отборами и колонками таблицы; ошибка сервера видна', async () => {
  const asked: string[] = []
  const { user } = open('/transactions?from=2026-02&item=5&gaps=1', {
    file: (query) => {
      asked.push(query)
      return query.includes('pdf') ? { status: 504, body: { message: 'Запрос выполнялся слишком долго' } } : { status: 200, body: 'файл' }
    },
  })
  await screen.findByText('ИП 1')

  await user.click(screen.getByRole('button', { name: 'Скачать Excel' }))
  await waitFor(() => expect(saveFile).toHaveBeenCalledTimes(1))
  // Заголовка с именем в ответе теста нет — остаётся запасное.
  expect(vi.mocked(saveFile).mock.calls[0]![1]).toBe('provodki.xlsx')
  expect(asked[0]).toMatch(/from=2026-02-01&to=2026-03-01/)
  expect(asked[0]).toMatch(/item=5/)
  // «Период» обычно скрыт, но при отборе пропусков стоит в таблице — значит, и в файле.
  expect(asked[0]).toMatch(/fields=date,period,sum_dash,division,item,sub_item,sender,description,comment2,bank,organization/)
  expect(asked[0]).not.toMatch(/limit|cursor/)

  await user.click(screen.getByRole('button', { name: 'Скачать PDF' }))
  await waitFor(() => expect(asked).toHaveLength(2))
  await waitFor(() => expect(screen.getByRole<HTMLButtonElement>('button', { name: 'Скачать PDF' }).disabled).toBe(false))
  expect(saveFile).toHaveBeenCalledTimes(1)
})
