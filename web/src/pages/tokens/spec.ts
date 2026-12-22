/** Спецификация API для разработчика сервиса: сам файл и страница Swagger UI. */
export const specUrl = '/api/external.yaml'
export const specDocsUrl = '/api/docs/external'

/** Сервер не знает своего внешнего адреса, а скачанному файлу он нужен: подставляем адрес сайта. */
export function withOrigin(spec: string, origin: string): string {
  return spec.replace(/^( *- url: )\/$/m, `$1${origin}`).replaceAll('https://адрес-сайта', origin)
}

export async function downloadSpec(): Promise<void> {
  const res = await fetch(specUrl)
  if (!res.ok) throw new Error(`HTTP ${res.status}`)

  const url = URL.createObjectURL(new Blob([withOrigin(await res.text(), location.origin)], { type: 'application/yaml' }))
  const link = document.createElement('a')
  link.href = url
  link.download = 'investudy-api.yaml'
  link.click()
  // Не сразу: часть браузеров начинает читать файл уже после click().
  setTimeout(() => URL.revokeObjectURL(url), 10_000)
}
