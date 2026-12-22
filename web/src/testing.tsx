// Помощники компонентных тестов: подмена fetch ответами API и обёртка с провайдерами.
import { QueryClientProvider } from '@tanstack/react-query'
import { render } from '@testing-library/react'
import type { ReactNode } from 'react'
import { vi } from 'vitest'
import { Router } from 'wouter'
import { memoryLocation } from 'wouter/memory-location'

import type { Me } from '@/api'
import { createQueryClient } from '@/session'

export interface Reply {
  status: number
  body?: unknown
}

/** Подменяет fetch: ключ — «МЕТОД /путь», неописанный запрос роняет тест, а не молчит. */
export function mockApi(routes: Record<string, (req: Request) => Reply | Promise<Reply>>) {
  const spy = vi.fn<typeof fetch>(async (input) => {
    const req = input as Request
    const key = `${req.method} ${new URL(req.url).pathname}`
    const handler = routes[key]
    if (!handler) throw new Error(`Неожиданный запрос: ${key}`)
    const r = await handler(req)
    return new Response(r.body === undefined ? null : JSON.stringify(r.body), {
      status: r.status,
      headers: { 'Content-Type': 'application/json' },
    })
  })
  vi.stubGlobal('fetch', spy)
  return spy
}

export function renderApp(ui: ReactNode, path = '/') {
  const [pathname = '/', search = ''] = path.split('?')
  const { hook, searchHook } = memoryLocation({ path: pathname, searchPath: search })
  return render(
    <QueryClientProvider client={createQueryClient()}>
      <Router hook={hook} searchHook={searchHook}>{ui}</Router>
    </QueryClientProvider>,
  )
}

export const admin: Me = { id: 1, login: 'admin', role: 'cfo', is_admin: true, has_report: true, sees_unmapped: true }
