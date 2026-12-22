import { Alert } from '@/ui/Card'

/** Рабочим остался прежний срез: новейший пуст. */
export function StaleAlert() {
  return (
    <Alert tone="warning" title="Показаны не самые свежие данные">
      Последняя загрузка оказалась пустой, цифры взяты из предыдущей.
    </Alert>
  )
}
