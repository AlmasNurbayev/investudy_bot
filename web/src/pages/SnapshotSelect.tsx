import { useQuery } from '@tanstack/react-query'

import { api, unwrap } from '@/api'
import { formatDateTime } from '@/format'
import { Select, type Option } from '@/ui/Select'

/** Последний срез: в адресе его нет, поэтому ссылка всегда открывает свежие данные. */
const latest = 'latest'

/** Выбор среза. shown — срез показанных данных: по нему подписан выбранный, если в списке его уже нет. */
export function SnapshotSelect({ value, shown, onChange }: {
  value?: number
  shown?: { id: number; taken_at: string }
  onChange: (id: number | undefined) => void
}) {
  const { data } = useQuery({ queryKey: ['snapshots'], queryFn: () => unwrap(api.GET('/api/snapshots')) })

  const options: Option[] = (data?.items ?? []).map((s) => ({
    value: String(s.id),
    label: `${formatDateTime(s.taken_at)}${s.row_count === 0 ? ' — пустая загрузка' : ''}`,
    disabled: s.row_count === 0,
  }))
  // Срез из ссылки может быть старше списка, который отдаёт сервер.
  if (value && !options.some((o) => o.value === String(value))) {
    options.push({ value: String(value), label: shown?.id === value ? formatDateTime(shown.taken_at) : `Загрузка № ${value}` })
  }

  return (
    <Select
      label="Данные"
      value={value ? String(value) : latest}
      onChange={(v) => onChange(v === latest ? undefined : Number(v))}
      options={[{ value: latest, label: 'Последние' }, ...options]}
    />
  )
}
