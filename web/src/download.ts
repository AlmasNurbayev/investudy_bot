/** Отдаёт файл браузеру под именем name. */
export function saveFile(blob: Blob, name: string) {
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = name
  link.click()
  // Не сразу: часть браузеров начинает читать файл уже после click().
  setTimeout(() => URL.revokeObjectURL(url), 10_000)
}
