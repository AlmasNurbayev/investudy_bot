import { dismissToast, useToasts } from './toast'

/** Область уведомлений; экранные дикторы читают новое сообщение сразу. */
export function Toaster() {
  const items = useToasts()
  return (
    <section className="ui-toasts" aria-label="Уведомления">
      {items.map((it) => (
        <div key={it.id} className={`ui-toast ui-toast--${it.tone}`} role={it.tone === 'error' ? 'alert' : 'status'}>
          <span>{it.text}</span>
          <button type="button" className="ui-toast__close" aria-label="Закрыть" onClick={() => dismissToast(it.id)}>
            ✕
          </button>
        </div>
      ))}
    </section>
  )
}
