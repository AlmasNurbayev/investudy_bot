import { lazy, Suspense } from 'react'
import { Link, Route, Switch } from 'wouter'

import { errorText } from '@/api'
import { ErrorBoundary } from '@/ErrorBoundary'
import { AppLayout } from '@/layout/AppLayout'
import { HomePage } from '@/pages/HomePage'
import { LoginPage } from '@/pages/LoginPage'
import { useMe } from '@/session'
import { Button, Loading } from '@/ui/Button'
import { Result } from '@/ui/Card'

// Разделы грузятся лениво: у каждого свой файл, страница входа за них не платит.
const PnlPage = lazy(() => import('@/pages/pnl/PnlPage'))
const DivisionPage = lazy(() => import('@/pages/division/DivisionPage'))
const TransactionsPage = lazy(() => import('@/pages/transactions/TransactionsPage'))
const UsersPage = lazy(() => import('@/pages/users/UsersPage'))
const TokensPage = lazy(() => import('@/pages/tokens/TokensPage'))
const StructurePage = lazy(() => import('@/pages/structure/StructurePage'))
const SettingsPage = lazy(() => import('@/pages/settings/SettingsPage'))

export function App() {
  const me = useMe()

  if (me.isPending) return <Loading />
  // Есть прежние данные — неудачное фоновое обновление экран не отбирает.
  if (me.data === undefined) {
    return <Result title={errorText(me.error)} actions={<Button onPress={() => void me.refetch()}>Повторить</Button>} />
  }
  // Адрес не меняется: после входа человек попадёт на страницу, ссылку на которую открыл.
  if (me.data === null) return <LoginPage />

  return (
    <AppLayout me={me.data}>
      <ErrorBoundary>
        <Suspense fallback={<Loading />}>
          <Switch>
            <Route path="/">
              <HomePage me={me.data} />
            </Route>
            {me.data.has_report && <Route path="/pnl" component={PnlPage} />}
            {me.data.has_report && (
              <Route path="/division">
                <DivisionPage me={me.data} />
              </Route>
            )}
            {me.data.has_report && (
              <Route path="/transactions">
                <TransactionsPage me={me.data} />
              </Route>
            )}
            {/* Скрыть раздел — удобство, а не защита: права проверяет API по /api/admin/. */}
            {me.data.is_admin && (
              <Route path="/admin/users">
                <UsersPage me={me.data} />
              </Route>
            )}
            {me.data.is_admin && <Route path="/admin/tokens" component={TokensPage} />}
            {me.data.is_admin && <Route path="/admin/pnl-structure" component={StructurePage} />}
            {me.data.is_admin && <Route path="/admin/settings" component={SettingsPage} />}
            <Route>
              <Result title="Страница не найдена" text="Её нет, или у вас нет к ней доступа." actions={<Link href="/" className="ui-link">На главную</Link>} />
            </Route>
          </Switch>
        </Suspense>
      </ErrorBoundary>
    </AppLayout>
  )
}
