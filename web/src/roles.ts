import type { Role } from '@/api'

const titles: Record<Role, string> = {
  division_head: 'Руководитель отдела',
  coo: 'Операционный директор',
  cco: 'Коммерческий директор',
  founder: 'Учредитель',
  cfo: 'Финансовый директор',
}

export const roleOptions = Object.entries(titles).map(([value, label]) => ({ value: value as Role, label }))

/** Роль может прийти и вне контракта — viewer из старой таблицы бота. */
export function isRole(role: string): role is Role {
  return role in titles
}

export function roleTitle(role: Role): string {
  return titles[role] ?? 'Роль не назначена'
}
