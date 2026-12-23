import { useState } from 'react'

import { errorLine, type Me, type User } from '@/api'
import { formatDateTime } from '@/format'
import { roleTitle } from '@/roles'
import { Button, Loading } from '@/ui/Button'
import { Card, ErrorAlert, Tag } from '@/ui/Card'
import { ConfirmButton } from '@/ui/overlays'
import { toast } from '@/ui/toast'

import { PasswordModal } from './PasswordModal'
import { userName, useUpdateUser, useUsers } from './queries'
import { UserFormModal } from './UserFormModal'

type Dialog = { kind: 'create' } | { kind: 'edit' | 'password'; user: User }

export default function UsersPage({ me }: { me: Me }) {
  const users = useUsers()
  const [dialog, setDialog] = useState<Dialog | null>(null)
  const close = () => setDialog(null)

  return (
    <Card
      title="Пользователи"
      extra={
        <Button variant="primary" onPress={() => setDialog({ kind: 'create' })}>
          Добавить
        </Button>
      }
    >
      {users.isError && <ErrorAlert error={users.error} />}
      {users.isPending && <Loading />}
      {users.data && (
        <div className="ui-table-wrap">
          <table className="ui-table">
            <thead>
              <tr>
                <th>Пользователь</th>
                <th>Роль</th>
                <th>Telegram-id</th>
                <th>Доступ</th>
                <th>Был на сайте</th>
                <th aria-label="Действия" />
              </tr>
            </thead>
            <tbody>
              {users.data.map((u) => (
                <UserRow
                  key={u.id}
                  user={u}
                  me={me}
                  onEdit={() => setDialog({ kind: 'edit', user: u })}
                  onPassword={() => setDialog({ kind: 'password', user: u })}
                />
              ))}
            </tbody>
          </table>
        </div>
      )}
      {dialog?.kind === 'create' && <UserFormModal me={me} onClose={close} />}
      {dialog?.kind === 'edit' && <UserFormModal user={dialog.user} me={me} onClose={close} />}
      {dialog?.kind === 'password' && <PasswordModal user={dialog.user} me={me} onClose={close} />}
    </Card>
  )
}

function UserRow({ user, me, onEdit, onPassword }: { user: User; me: Me; onEdit: () => void; onPassword: () => void }) {
  const update = useUpdateUser(me)
  const name = userName(user)

  const setBlocked = (blocked: boolean) =>
    update.mutate(
      { id: user.id, changes: { blocked } },
      {
        onSuccess: () => toast.success(blocked ? `Пользователь ${name} заблокирован` : `Пользователь ${name} разблокирован`),
        onError: (err) => toast.error(errorLine(err)),
      },
    )

  return (
    <tr>
      <td>
        {name}
        {user.username && user.username !== name && <div className="ui-muted">{user.username}</div>}
      </td>
      <td>
        {roleTitle(user.role)}
        {user.divisions.length > 0 && <div className="ui-muted">{user.divisions.map((d) => d.name).join(', ')}</div>}
        {user.is_admin && (
          <div>
            <Tag tone="info">Администратор</Tag>
          </div>
        )}
      </td>
      <td>{user.telegram_id ?? '—'}</td>
      <td>
        {user.blocked_at ? <Tag tone="error">Заблокирован</Tag> : <Tag tone="success">Открыт</Tag>}
        {user.login && !user.has_password && <Tag tone="warning">Нет пароля</Tag>}
      </td>
      {/* Прочерк — не только «не входил»: выход и смена пароля гасят сессии, а время хранится в них. */}
      <td>{user.last_seen_at ? formatDateTime(user.last_seen_at) : '—'}</td>
      <td className="ui-table__actions">
        <Button size="sm" onPress={onEdit}>
          Изменить
        </Button>
        {/* Без логина на сайт не войти, и пароль API не примет. */}
        {user.login && (
          <Button size="sm" onPress={onPassword}>
            Пароль
          </Button>
        )}
        {user.blocked_at && (
          <Button size="sm" onPress={() => setBlocked(false)} loading={update.isPending}>
            Разблокировать
          </Button>
        )}
        {!user.blocked_at && user.id !== me.id && (
          <ConfirmButton
            question={`Заблокировать ${name}? Доступ к сайту и боту закроется сразу, токены пользователя будут отозваны без возврата.`}
            loading={update.isPending}
            onConfirm={() => setBlocked(true)}
          >
            Заблокировать
          </ConfirmButton>
        )}
      </td>
    </tr>
  )
}
