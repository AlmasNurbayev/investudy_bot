import { zodResolver } from '@hookform/resolvers/zod'
import { useForm, useWatch } from 'react-hook-form'

import type { Me, User, UserUpdate } from '@/api'
import { CheckboxField, MultiSelectField, SelectField, TextField } from '@/form/fields'
import { isRole, roleOptions } from '@/roles'
import { Button } from '@/ui/Button'
import { ErrorAlert } from '@/ui/Card'
import { Modal } from '@/ui/overlays'
import { toast } from '@/ui/toast'
import { z } from '@/zod'

import { useCreateUser, useDivisions, userName, useUpdateUser } from './queries'

// Правила сервера, о которых можно сказать сразу у поля. Длину пароля проверяет только он:
// минимум лежит в настройках.
const schema = z
  .object({
    creating: z.boolean(),
    login: z.string().trim(),
    password: z.string(),
    username: z.string().trim(),
    telegramId: z.string().trim().regex(/^([1-9]\d{0,14})?$/, 'Только цифры, без @ и пробелов'),
    role: z.string().refine(isRole, 'Роль не выбрана'),
    divisionIds: z.array(z.string()),
    isAdmin: z.boolean(),
  })
  .superRefine((v, ctx) => {
    const fail = (field: keyof typeof v, message: string) => ctx.addIssue({ code: 'custom', path: [field], message })
    if (!v.login && !v.telegramId) fail('login', 'Нужен логин или Telegram-id, иначе войти некуда')
    if (v.creating && v.login && !v.password) fail('password', 'Для входа на сайт нужен пароль')
    if (v.creating && !v.login && v.password) fail('login', 'Пароль без логина не нужен')
    if (v.role === 'division_head' && v.divisionIds.length === 0) fail('divisionIds', 'Подразделение не выбрано')
  })
type UserForm = z.input<typeof schema>

/** Без user — новый пользователь. */
export function UserFormModal({ user, me, onClose }: { user?: User; me: Me; onClose: () => void }) {
  const divisions = useDivisions()
  const create = useCreateUser()
  const update = useUpdateUser(me)
  const { control, handleSubmit } = useForm<UserForm, unknown, z.output<typeof schema>>({
    resolver: zodResolver(schema),
    defaultValues: {
      creating: !user,
      login: user?.login ?? '',
      password: '',
      username: user?.username ?? '',
      telegramId: user?.telegram_id ? String(user.telegram_id) : '',
      role: user && isRole(user.role) ? user.role : '',
      divisionIds: user?.divisions.map((d) => String(d.id)) ?? [],
      isAdmin: user?.is_admin ?? false,
    },
  })
  const role = useWatch({ control, name: 'role' })

  const submit = (v: z.output<typeof schema>) => {
    const fields: Omit<UserUpdate, 'blocked'> = {
      login: v.login || null,
      telegram_id: v.telegramId ? Number(v.telegramId) : null,
      username: v.username || null,
      role: v.role,
      // Подразделения бывают только у руководителя отдела; выбранные до смены роли не шлём.
      division_ids: v.role === 'division_head' ? v.divisionIds.map(Number) : [],
      is_admin: v.isAdmin,
    }
    const onSuccess = (saved: User) => {
      toast.success(user ? `Изменения сохранены: ${userName(saved)}` : `Пользователь ${userName(saved)} создан`)
      onClose()
    }
    if (user) update.mutate({ id: user.id, changes: fields }, { onSuccess })
    else create.mutate({ ...fields, blocked: false, password: v.password || null }, { onSuccess })
  }

  const error = create.error ?? update.error ?? divisions.error
  const pending = create.isPending || update.isPending
  const self = user?.id === me.id

  return (
    <Modal title={user ? `Пользователь ${userName(user)}` : 'Новый пользователь'} onClose={onClose}>
      <form noValidate onSubmit={(e) => void handleSubmit(submit)(e)}>
        <TextField control={control} name="login" label="Логин" hint="Для входа на сайт" autoComplete="off" />
        {!user && <TextField control={control} name="password" label="Пароль" type="password" autoComplete="new-password" />}
        <TextField control={control} name="telegramId" label="Telegram-id" hint="Для доступа к боту. Число, а не @username" autoComplete="off" />
        <TextField control={control} name="username" label="Имя" hint="Подпись в списке" autoComplete="off" />
        <SelectField control={control} name="role" label="Роль" placeholder="Выберите роль" options={roleOptions} required />
        {role === 'division_head' && (
          <MultiSelectField
            control={control}
            name="divisionIds"
            label="Подразделения"
            hint="Одно или несколько. Данные остальных руководитель не видит"
            placeholder="Выберите подразделения"
            options={(divisions.data ?? []).map((d) => ({ value: String(d.id), label: d.name }))}
            required
          />
        )}
        <CheckboxField
          control={control}
          name="isAdmin"
          label="Администратор"
          hint={self ? 'Снять права администратора с себя нельзя' : 'Пользователи, токены и настройки. На глубину отчёта не влияет'}
          disabled={self}
        />
        {error && <ErrorAlert error={error} />}
        <div className="ui-actions">
          <Button onPress={onClose}>Отмена</Button>
          <Button variant="primary" type="submit" loading={pending}>
            {user ? 'Сохранить' : 'Создать'}
          </Button>
        </div>
      </form>
    </Modal>
  )
}
