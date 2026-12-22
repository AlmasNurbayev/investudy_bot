// Даты для интерфейса. Зона — Алматы, а не браузера: в ней же считают срезы база, парсер и бот,
// и одно и то же время у всех читателей обязано выглядеть одинаково.
const TIME_ZONE = 'Asia/Almaty'

const dateTime = new Intl.DateTimeFormat('ru-RU', { dateStyle: 'short', timeStyle: 'short', timeZone: TIME_ZONE })
// en-CA даёт ГГГГ-ММ-ДД — формат <input type="date">.
const isoDay = new Intl.DateTimeFormat('en-CA', { year: 'numeric', month: '2-digit', day: '2-digit', timeZone: TIME_ZONE })

export function formatDateTime(iso: string): string {
  return dateTime.format(new Date(iso))
}

/** День без времени, «ГГГГ-ММ-ДД» → «ДД.ММ.ГГГГ»: через Date он уехал бы на сутки в другой зоне. */
export function formatDay(day: string): string {
  return day.split('-').reverse().join('.')
}

/** Сегодня в Алматы, «ГГГГ-ММ-ДД». */
export function today(now: Date = new Date()): string {
  return isoDay.format(now)
}

/** Конец дня «ГГГГ-ММ-ДД» в Алматы: «действует до 31-го» включает 31-е. Смещение постоянное, UTC+5. */
export function endOfDay(day: string): string {
  return `${day}T23:59:59+05:00`
}
