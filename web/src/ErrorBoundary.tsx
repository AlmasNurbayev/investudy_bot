import { Component, type ReactNode } from 'react'

import { Button } from '@/ui/Button'
import { Result } from '@/ui/Card'

/**
 * Раздел не открылся. Обычная причина — выкладка новой версии при открытой вкладке: файла
 * раздела со старым именем на сервере уже нет, и без этого экрана страница осталась бы пустой.
 */
export class ErrorBoundary extends Component<{ children: ReactNode }, { failed: boolean }> {
  override state = { failed: false }

  static getDerivedStateFromError() {
    return { failed: true }
  }

  override render() {
    if (!this.state.failed) return this.props.children
    return (
      <Result
        title="Раздел не открылся"
        text="Возможно, сайт обновился, пока вкладка была открыта."
        actions={<Button onPress={() => globalThis.location.reload()}>Обновить страницу</Button>}
      />
    )
  }
}
