import { expect, it } from 'vitest'

import { withOrigin } from './spec'

// Что в настоящей спецификации эти строки есть, проверяет api/external_test.go.
it('в скачанную спецификацию подставлен адрес сайта', () => {
  const spec = 'info:\n  description: |\n    export URL=https://адрес-сайта TOKEN=inv_...\nservers:\n  - url: /\npaths: {}\n'

  expect(withOrigin(spec, 'https://fin.example.kz')).toBe(
    'info:\n  description: |\n    export URL=https://fin.example.kz TOKEN=inv_...\nservers:\n  - url: https://fin.example.kz\npaths: {}\n',
  )
})
