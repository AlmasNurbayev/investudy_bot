import { readFileSync } from 'node:fs'

import { expect, it } from 'vitest'

import { withOrigin } from './spec'

it('в скачанную спецификацию подставлен адрес сайта', () => {
  const spec = withOrigin(readFileSync('../api/external.yaml', 'utf8'), 'https://fin.example.kz')

  expect(spec).toContain('\n  - url: https://fin.example.kz\n')
  expect(spec).toContain('export URL=https://fin.example.kz TOKEN=')
  expect(spec).not.toContain('адрес-сайта')
})
