import type { Role } from '@/api'

const titles: Record<Role, string> = {
  division_head: 'Руководитель отдела',
  coo: 'Операционный директор',
  cco: 'Коммерческий директор',
  founder: 'Учредитель',
  cfo: 'Финансовый директор',
}

/** Роль может быть и вне контракта: viewer из старой таблицы бота отчёта не даёт. */
export function roleTitle(role: Role): string {
  return titles[role] ?? 'Роль не назначена'
}
