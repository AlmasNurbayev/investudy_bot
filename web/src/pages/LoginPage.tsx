import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useForm } from 'react-hook-form'

import { api, unwrap } from '@/api'
import logo from '@/assets/logo.svg'
import { TextField } from '@/form/fields'
import { forget, meKey } from '@/session'
import { Button } from '@/ui/Button'
import { Card, ErrorAlert } from '@/ui/Card'
import { z } from '@/zod'

const schema = z.object({
  login: z.string().trim().min(1, 'Введите логин'),
  password: z.string().min(1, 'Введите пароль'),
})
type LoginForm = z.infer<typeof schema>

export function LoginPage() {
  const qc = useQueryClient()
  const { control, handleSubmit } = useForm<LoginForm>({
    resolver: zodResolver(schema),
    defaultValues: { login: '', password: '' },
  })
  const login = useMutation({
    mutationFn: (body: LoginForm) => unwrap(api.POST('/api/auth/login', { body })),
    onSuccess: (me) => {
      // Сессия могла кончиться сама, без выхода, — данные прошлого пользователя тогда ещё в кеше.
      forget(qc)
      qc.setQueryData(meKey, me)
    },
  })

  return (
    <main className="app-login">
      <img className="app-login__logo" src={logo} alt="Investudy" width="180" height="34" />
      <Card title="Вход">
        <form noValidate onSubmit={(e) => void handleSubmit((v) => login.mutate(v))(e)}>
          <TextField control={control} name="login" label="Логин" autoComplete="username" required />
          <TextField control={control} name="password" label="Пароль" type="password" autoComplete="current-password" required />
          {login.isError && <ErrorAlert error={login.error} />}
          <Button variant="primary" type="submit" loading={login.isPending}>
            Войти
          </Button>
        </form>
      </Card>
    </main>
  )
}
