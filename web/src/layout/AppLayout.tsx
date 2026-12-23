import type { ReactNode } from 'react'
import { Link, useRoute } from 'wouter'

import { errorText, type Me } from '@/api'
import logo from '@/assets/logo.svg'
import { useLogout } from '@/session'
import { Button } from '@/ui/Button'
import { toast } from '@/ui/toast'

export function AppLayout({ me, children }: { me: Me; children: ReactNode }) {
  const logout = useLogout()

  return (
    <div className="app-layout">
      <aside className="app-sider">
        <div className="app-brand">
          <img src={logo} alt="Investudy" width="148" height="28" />
        </div>
        <nav className="ui-nav" aria-label="Разделы">
          <NavLink href="/">{me.has_report ? 'Дашборд' : 'Главная'}</NavLink>
          {me.has_report && <NavLink href="/pnl">ОПиУ</NavLink>}
          {me.has_report && <NavLink href="/division">Подразделение</NavLink>}
          {me.has_report && <NavLink href="/transactions">Детальные данные</NavLink>}
          {me.is_admin && (
            <section className="ui-nav__group" aria-labelledby="nav-admin">
              <h2 id="nav-admin" className="ui-nav__title">
                Администрирование
              </h2>
              <NavLink href="/admin/users">Пользователи</NavLink>
              <NavLink href="/admin/tokens">Токены</NavLink>
              <NavLink href="/admin/pnl-structure">Структура ОПиУ</NavLink>
              <NavLink href="/admin/settings">Настройки</NavLink>
            </section>
          )}
        </nav>
      </aside>
      <div className="app-main">
        <header className="app-header">
          <span>{me.login ?? me.username}</span>
          <Button onPress={() => logout.mutate(undefined, { onError: (err) => toast.error(errorText(err)) })} loading={logout.isPending}>
            Выйти
          </Button>
        </header>
        <main className="app-content">{children}</main>
      </div>
    </div>
  )
}

function NavLink({ href, children }: { href: string; children: ReactNode }) {
  const [active] = useRoute(href)
  return (
    <Link href={href} aria-current={active ? 'page' : undefined}>
      {children}
    </Link>
  )
}
