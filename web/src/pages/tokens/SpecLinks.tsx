import { useState } from 'react'

import { Button } from '@/ui/Button'
import { toast } from '@/ui/toast'

import { downloadSpec, specDocsUrl } from './spec'

/** Что передать разработчику сервиса вместе с токеном. */
export function SpecLinks() {
  const [loading, setLoading] = useState(false)

  const download = async () => {
    setLoading(true)
    try {
      await downloadSpec()
    } catch {
      toast.error('Не удалось скачать описание API. Попробуйте ещё раз')
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="app-spec">
      <span>Описание API для сервиса:</span>
      <a className="ui-link" href={specDocsUrl} target="_blank" rel="noreferrer">
        Открыть
      </a>
      <Button size="sm" loading={loading} onPress={() => void download()}>
        Скачать
      </Button>
    </div>
  )
}
