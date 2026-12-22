// Кнопки и индикатор загрузки на React Aria: поведение и доступность — из библиотеки,
// внешний вид — классы ui-* из ui.css на токенах --inv-*.
import type { ReactNode } from 'react'
import { Button as AriaButton, type ButtonProps as AriaButtonProps } from 'react-aria-components'

export type ButtonVariant = 'primary' | 'secondary' | 'danger'

interface ButtonProps extends Omit<AriaButtonProps, 'className' | 'children' | 'isPending'> {
  variant?: ButtonVariant
  size?: 'md' | 'sm'
  /** Идёт запрос: кнопка показывает индикатор и не нажимается, фокус остаётся на ней. */
  loading?: boolean
  children: ReactNode
}

export function Button({ variant = 'secondary', size = 'md', loading, children, ...rest }: ButtonProps) {
  return (
    <AriaButton {...rest} isPending={loading} className={`ui-button ui-button--${variant} ui-button--${size}`}>
      {loading && <Spinner />}
      {children}
    </AriaButton>
  )
}

function Spinner() {
  return <span className="ui-spinner" aria-hidden="true" />
}

/** Загрузка страницы или раздела. */
export function Loading() {
  return (
    <output className="ui-loading" aria-label="Загрузка">
      <Spinner />
    </output>
  )
}
