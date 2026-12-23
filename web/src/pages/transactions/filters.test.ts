import { expect, it } from 'vitest'

import { parseFilters, subItemsOf, toQuery } from './filters'

const parse = (search: string) => parseFilters(new URLSearchParams(search), '2026-12-23')

it('без отборов — текущий месяц; декабрь кончается первым января', () => {
  expect(toQuery(parse(''))).toEqual({ from: '2026-12-01', to: '2027-01-01' })
})

it('месяцы включительно, списки через запятую, 0 — не заполнено', () => {
  expect(toQuery(parse('from=2026-01&to=2026-03&item=3,5&sub_item=0&division=7&gaps=1&snapshot=4'))).toEqual({
    from: '2026-01-01', to: '2026-04-01', item: [3, 5], sub_item: [0], division: [7], gaps: true, snapshot: 4,
  })
})

it('испорченный адрес не ломает страницу', () => {
  expect(parse('from=2026-13&to=вчера&item=a,,5&snapshot=x')).toMatchObject({ from: '2026-12', to: '2026-12', item: [5], snapshot: undefined })
  expect(parse('from=2026-05&to=2026-02')).toMatchObject({ from: '2026-05', to: '2026-05' })
  expect(parse('to=2026-02')).toMatchObject({ from: '2026-02', to: '2026-02' })
})

it('подстатья под двумя статьями в списке одна', () => {
  const rent = { id: 1, name: 'аренда' }
  const d = {
    snapshot: { id: 1, taken_at: '', stale: false },
    divisions: [],
    items: [{ id: 3, name: 'админ', sub_items: [rent] }, { id: 4, name: 'произв', sub_items: [{ id: 2, name: 'авто' }, rent] }],
  }
  expect(subItemsOf(d, []).map((s) => s.name)).toEqual(['авто', 'аренда'])
  expect(subItemsOf(d, [3])).toEqual([rent])
})
