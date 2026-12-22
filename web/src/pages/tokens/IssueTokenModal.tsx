import { zodResolver } from '@hookform/resolvers/zod'
import { useForm } from 'react-hook-form'

import type { TokenIssued, User } from '@/api'
import { SelectField, TextField } from '@/form/fields'
import { endOfDay, today } from '@/format'
import { userName } from '@/pages/users/queries'
import { roleTitle } from '@/roles'
import { Button } from '@/ui/Button'
import { Alert, ErrorAlert } from '@/ui/Card'
import { CopyButton } from '@/ui/CopyButton'
import { Modal } from '@/ui/overlays'
import { z } from '@/zod'

import { SpecLinks } from './SpecLinks'
import { useIssueToken } from './queries'

const schema = z.object({
  name: z.string().trim().min(1, 'Укажите, для какого сервиса токен').max(100, 'Не длиннее 100 символов'),
  userId: z.string().min(1, 'Пользователь не выбран'),
  expires: z.string().refine((d) => d === '' || d >= today(), 'Эта дата уже прошла'),
})
type IssueForm = z.infer<typeof schema>

export function IssueTokenModal({ users, onClose }: { users: User[]; onClose: () => void }) {
  const issue = useIssueToken()
  const { control, handleSubmit } = useForm<IssueForm>({
    resolver: zodResolver(schema),
    defaultValues: { name: '', userId: '', expires: '' },
  })

  if (issue.data) return <IssuedToken issued={issue.data} onClose={onClose} />

  const submit = (v: IssueForm) =>
    issue.mutate({ name: v.name, user_id: Number(v.userId), expires_at: v.expires ? endOfDay(v.expires) : null })

  // Токен заблокированного пользователя не заработал бы, API такой и не выпустит.
  const options = users.filter((u) => !u.blocked_at).map((u) => ({ value: String(u.id), label: `${userName(u)} — ${roleTitle(u.role)}` }))

  return (
    // Пока запрос идёт, окно не закрыть: токен выпустился бы, а показать его было бы негде.
    <Modal title="Новый токен" onClose={onClose} locked={issue.isPending}>
      <form noValidate onSubmit={(e) => void handleSubmit(submit)(e)}>
        <TextField control={control} name="name" label="Имя" hint="Для какого сервиса токен" required />
        <SelectField
          control={control}
          name="userId"
          label="Пользователь"
          hint="Сервис увидит те же данные, что и этот пользователь"
          placeholder="Выберите пользователя"
          options={options}
          required
        />
        <TextField control={control} name="expires" type="date" label="Действует до" hint="Включительно. Пусто — бессрочный" min={today()} />
        {issue.isError && <ErrorAlert error={issue.error} />}
        <div className="ui-actions">
          <Button onPress={onClose} isDisabled={issue.isPending}>
            Отмена
          </Button>
          <Button variant="primary" type="submit" loading={issue.isPending}>
            Выпустить
          </Button>
        </div>
      </form>
    </Modal>
  )
}

/** Токен показывается один раз, поэтому окно не закрывается ни Esc, ни щелчком мимо. */
function IssuedToken({ issued, onClose }: { issued: TokenIssued; onClose: () => void }) {
  return (
    <Modal title={`Токен «${issued.info.name}» выпущен`} onClose={onClose} locked>
      <Alert tone="warning" title="Скопируйте токен сейчас">
        <div className="app-secret">
          <code>{issued.token}</code>
          <CopyButton text={issued.token} />
        </div>
        После закрытия окна увидеть его снова нельзя. Потеряли — отзовите и выпустите новый.
      </Alert>
      <SpecLinks />
      <div className="ui-actions">
        <Button variant="primary" onPress={onClose}>
          Готово
        </Button>
      </div>
    </Modal>
  )
}
