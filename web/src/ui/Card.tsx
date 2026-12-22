// Простые блоки разметки: карточка, сообщение, метка, страница-итог.
import type { ReactNode } from 'react'

import { ApiError, errorText } from '@/api'

export function Card({ title, extra, children }: { title?: ReactNode; extra?: ReactNode; children: ReactNode }) {
  return (
    <section className="ui-card">
      {(title || extra) && (
        <header className="ui-card__header">
          {title && <h1 className="ui-card__title">{title}</h1>}
          {extra}
        </header>
      )}
      <div className="ui-card__body">{children}</div>
    </section>
  )
}

type Tone = 'error' | 'warning' | 'info' | 'success'

/** В длинной форме ошибка появляется ниже края окна, и отправка выглядела бы безответной. */
function reveal(el: HTMLElement | null) {
  // В jsdom прокрутки нет.
  el?.scrollIntoView?.({ block: 'nearest' })
}

/** Сообщение в потоке страницы. Ошибка объявляется экранным дикторам сразу (role="alert"). */
export function Alert({ tone, title, children }: { tone: Tone; title: ReactNode; children?: ReactNode }) {
  return (
    <div ref={tone === 'error' ? reveal : undefined} className={`ui-alert ui-alert--${tone}`} role={tone === 'error' ? 'alert' : 'status'}>
      <div className="ui-alert__title">{title}</div>
      {children && <div className="ui-alert__body">{children}</div>}
    </div>
  )
}

/** Ошибка запроса: сообщение сервера и нарушения проверки списком. */
export function ErrorAlert({ error }: { error: unknown }) {
  const problems = error instanceof ApiError ? error.problems : []
  return (
    <Alert tone="error" title={errorText(error)}>
      {problems.length > 0 && (
        <ul className="ui-alert__list">
          {problems.map((p) => (
            <li key={p}>{p}</li>
          ))}
        </ul>
      )}
    </Alert>
  )
}

export function Tag({ tone, children }: { tone?: Tone; children: ReactNode }) {
  return <span className={tone ? `ui-tag ui-tag--${tone}` : 'ui-tag'}>{children}</span>
}

/** Целая страница-итог: не найдено, ошибка загрузки. */
export function Result({ title, text, actions }: { title: ReactNode; text?: ReactNode; actions?: ReactNode }) {
  return (
    <section className="ui-result">
      <h1 className="ui-result__title">{title}</h1>
      {text && <p className="ui-muted">{text}</p>}
      {actions && <div className="ui-result__actions">{actions}</div>}
    </section>
  )
}
