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
        <Alert tone="info" title="Отчёты на сайте ещё в работе">
          Дашборд и ОПиУ появятся здесь. Пока сводка доступна в Telegram-боте.
        </Alert>
      ) : (
        <Alert tone="warning" title="Доступ к отчётам не настроен">
          Попросите администратора назначить вам роль.
        </Alert>
      )}
    </Card>
  )
}
