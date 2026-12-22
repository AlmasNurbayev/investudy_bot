// Проверка актуальности TS-типов: schema.d.ts обязан совпадать с тем, что генератор выдаёт
// из api/openapi.yaml сейчас. Если нет — make generate и закоммитить результат.
import { execFileSync } from 'node:child_process'
import { mkdtempSync, readFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

const committed = 'src/api/schema.d.ts'
const dir = mkdtempSync(join(tmpdir(), 'investudy-api-types-'))
try {
  const fresh = join(dir, 'schema.d.ts')
  execFileSync('npx', ['--no-install', 'openapi-typesafe', '../api/openapi.yaml', '-o', fresh], {
    stdio: ['ignore', 'ignore', 'inherit'],
  })
  if (readFileSync(fresh, 'utf8') !== readFileSync(committed, 'utf8')) {
    console.error(`${committed} устарел: выполните make generate и закоммитьте результат.`)
    process.exitCode = 1
  } else {
    console.log('TS-типы API актуальны.')
  }
} finally {
  rmSync(dir, { recursive: true, force: true })
}
