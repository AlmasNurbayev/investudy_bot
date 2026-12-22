import { useState } from 'react'

import { errorLine, type Token } from '@/api'
import { formatDateTime } from '@/format'
import { userName, useUsers } from '@/pages/users/queries'
import { Button, Loading } from '@/ui/Button'
import { Card, ErrorAlert, Tag } from '@/ui/Card'
import { ConfirmButton } from '@/ui/overlays'
import { toast } from '@/ui/toast'

import { IssueTokenModal } from './IssueTokenModal'
import { SpecLinks } from './SpecLinks'
import { useRevokeToken, useTokens } from './queries'
import { tokenStatus } from './status'

export default function TokensPage() {
  const tokens = useTokens()
  const users = useUsers()
  const [issuing, setIssuing] = useState(false)

  const error = tokens.error ?? users.error
  const names = new Map(users.data?.map((u) => [u.id, userName(u)]))

  return (
    <Card
      title="Токены"
      extra={
        <Button variant="primary" onPress={() => setIssuing(true)} isDisabled={!users.data}>
          Выпустить токен
        </Button>
      }
    >
      <p className="ui-muted">
        Токен открывает API стороннему сервису с правами выбранного пользователя, кроме администрирования. Сервис передаёт его в заголовке{' '}
        <code>Authorization: Bearer &lt;токен&gt;</code>.
      </p>
      <SpecLinks />
      {error && <ErrorAlert error={error} />}
      {(tokens.isPending || users.isPending) && !error && <Loading />}
      {tokens.data && !users.isPending && (
        <TokensTable tokens={tokens.data} names={names} loadedAt={new Date(tokens.dataUpdatedAt)} />
      )}
      {issuing && users.data && <IssueTokenModal users={users.data} onClose={() => setIssuing(false)} />}
    </Card>
  )
}

/** loadedAt — на этот момент верны и список, и посчитанный по нему статус «истёк». */
function TokensTable({ tokens, names, loadedAt }: { tokens: Token[]; names: Map<number, string>; loadedAt: Date }) {
  if (tokens.length === 0) return <p className="ui-table__empty">Токенов пока нет</p>

  return (
    <div className="ui-table-wrap">
      <table className="ui-table">
        <thead>
          <tr>
            <th>Имя</th>
            <th>Права пользователя</th>
            <th>Статус</th>
            <th>Действует до</th>
            <th>Последний запрос</th>
            <th>Выпущен</th>
            <th aria-label="Действия" />
          </tr>
        </thead>
        <tbody>
          {tokens.map((t) => (
            <TokenRow key={t.id} token={t} issuer={t.created_by ? names.get(t.created_by) : undefined} now={loadedAt} />
          ))}
        </tbody>
      </table>
    </div>
  )
}

function TokenRow({ token, issuer, now }: { token: Token; issuer?: string; now: Date }) {
  const revoke = useRevokeToken()
  const status = tokenStatus(token, now)

  return (
    <tr>
      <td>{token.name}</td>
      <td>{token.user.name}</td>
      <td>
        {status === 'active' && <Tag tone="success">Действует</Tag>}
        {status === 'expired' && <Tag tone="warning">Истёк</Tag>}
        {status === 'revoked' && <Tag>Отозван</Tag>}
      </td>
      <td>{token.expires_at ? formatDateTime(token.expires_at) : 'Бессрочный'}</td>
      <td>{token.last_used_at ? formatDateTime(token.last_used_at) : 'Не было'}</td>
      <td>
        {formatDateTime(token.created_at)}
        {issuer && <div className="ui-muted">{issuer}</div>}
      </td>
      <td className="ui-table__actions">
        {status === 'active' && (
          <ConfirmButton
            question={`Отозвать «${token.name}»? Сервис сразу потеряет доступ, вернуть токен нельзя.`}
            loading={revoke.isPending}
            onConfirm={() =>
              revoke.mutate(token.id, {
                onSuccess: () => toast.success(`Токен «${token.name}» отозван`),
                onError: (err) => toast.error(errorLine(err)),
              })
            }
          >
            Отозвать
          </ConfirmButton>
        )}
      </td>
    </tr>
  )
}
