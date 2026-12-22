import { useState } from 'react'

import { Button } from './Button'
import { toast } from './toast'

/** Копирует текст в буфер обмена; подпись меняется на «Скопировано». */
export function CopyButton({ text }: { text: string }) {
  const [copied, setCopied] = useState(false)

  const copy = async () => {
    try {
      // По http не с localhost браузер буфер не даёт вовсе (navigator.clipboard — undefined),
      // и молчаливая неудача стоила бы потерянного токена: пусть человек скопирует сам.
      await navigator.clipboard.writeText(text)
      setCopied(true)
      setTimeout(() => setCopied(false), 2000)
    } catch {
      toast.error('Браузер не дал скопировать — выделите текст и скопируйте вручную')
    }
  }

  return (
    <Button size="sm" onPress={() => void copy()}>
      {/* Обе надписи лежат друг на друге, видна одна: ширина кнопки не меняется, и текст рядом
          с ней не переносится заново. */}
      <span className="ui-copy">
        <span aria-hidden={copied}>Скопировать</span>
        <span aria-hidden={!copied}>Скопировано</span>
      </span>
    </Button>
  )
}
