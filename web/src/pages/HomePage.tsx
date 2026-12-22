import { lazy } from 'react'

import type { Me } from '@/api'
import { Alert, Card } from '@/ui/Card'

// Библиотека графиков большая: грузится вместе с дашбордом, а не со всем сайтом.
const DashboardPage = lazy(() => import('@/pages/dashboard/DashboardPage'))

export function HomePage({ me }: { me: Me }) {
  if (me.has_report) return <DashboardPage me={me} />
  return (
    <Card title="Главная">
      <Alert tone="warning" title="Доступ к отчётам не настроен">
        Попросите администратора назначить вам роль.
      </Alert>
    </Card>
  )
}
