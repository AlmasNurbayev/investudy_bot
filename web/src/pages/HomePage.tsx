import { Link } from 'wouter'

import type { Me } from '@/api'
import { roleTitle } from '@/roles'
import { Alert, Card } from '@/ui/Card'

/** Временная главная: её место займёт дашборд. */
export function HomePage({ me }: { me: Me }) {
  return (
    <Card title="Главная">
      <p>
        {roleTitle(me.role)}
        {me.division && `, подразделение «${me.division.name}»`}
      </p>
      {me.has_report ? (
        <p>
          <Link href="/pnl" className="ui-link">
            Открыть ОПиУ
          </Link>
          . Дашборд появится здесь позже.
        </p>
      ) : (
        <Alert tone="warning" title="Доступ к отчётам не настроен">
          Попросите администратора назначить вам роль.
        </Alert>
      )}
    </Card>
  )
}
