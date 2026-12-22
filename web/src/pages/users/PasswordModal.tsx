import { zodResolver } from '@hookform/resolvers/zod'
import { useForm } from 'react-hook-form'

import type { Me, User } from '@/api'
import { TextField } from '@/form/fields'
import { Button } from '@/ui/Button'
import { Alert, ErrorAlert } from '@/ui/Card'
import { Modal } from '@/ui/overlays'
import { toast } from '@/ui/toast'
import { z } from '@/zod'

import { userName, useSetPassword } from './queries'

const schema = z.object({ password: z.string().min(1, 'Введите пароль') })

export function PasswordModal({ user, me, onClose }: { user: User; me: Me; onClose: () => void }) {
  const set = useSetPassword(me)
  const { control, handleSubmit } = useForm<z.infer<typeof schema>>({ resolver: zodResolver(schema), defaultValues: { password: '' } })
  const self = user.id === me.id

  const submit = async ({ password }: z.infer<typeof schema>) => {
    try {
      await set.mutateAsync({ id: user.id, password })
    } catch {
      return // Ошибку показывает форма.
    }
    toast.success(self ? 'Пароль изменён, войдите с новым' : `Пароль для ${userName(user)} изменён`)
    onClose()
  }

  return (
    <Modal title={`Новый пароль: ${userName(user)}`} onClose={onClose}>
      <form noValidate onSubmit={(e) => void handleSubmit(submit)(e)}>
        <TextField control={control} name="password" label="Пароль" type="password" autoComplete="new-password" required />
        <Alert tone="info" title={self ? 'После смены вам придётся войти заново' : 'Пользователю придётся войти заново на всех устройствах'} />
        {set.isError && <ErrorAlert error={set.error} />}
        <div className="ui-actions">
          <Button onPress={onClose}>Отмена</Button>
          <Button variant="primary" type="submit" loading={set.isPending}>
            Сменить пароль
          </Button>
        </div>
      </form>
    </Modal>
  )
}
