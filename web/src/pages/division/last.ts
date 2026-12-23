// Последнее выбранное подразделение — привычка человека: хранится в браузере.
const STORAGE_KEY = 'division.last'

export function loadLast(): string | null {
  try {
    return localStorage.getItem(STORAGE_KEY)
  } catch {
    // Хранилище закрыто настройками браузера — откроется первое из списка.
    return null
  }
}

export function saveLast(id: string) {
  try {
    localStorage.setItem(STORAGE_KEY, id)
  } catch {
    // Не сохранилось — выбор действует, пока он в адресе.
  }
}
