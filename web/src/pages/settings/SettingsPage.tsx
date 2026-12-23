import { zodResolver } from '@hookform/resolvers/zod'
import type { ReactNode } from 'react'
import { useController, useForm, type DefaultValues, type FieldPath } from 'react-hook-form'

import type { Settings, SettingsPatch } from '@/api'
import { TextField } from '@/form/fields'
import { Button, Loading } from '@/ui/Button'
import { Card, ErrorAlert } from '@/ui/Card'
import { Checkboxes } from '@/ui/Checkboxes'
import { toast } from '@/ui/toast'
import { z } from '@/zod'

import { useSettings, useUpdateSettings } from './queries'

export default function SettingsPage() {
  const { data, error } = useSettings()

  return (
    <Card title="Настройки">
      <p className="ui-muted">Действуют сразу после сохранения и для всех пользователей. Каждый блок сохраняется отдельно.</p>
      {error && <ErrorAlert error={error} />}
      {!data && !error && <Loading />}
      {data && (
        <>
          <NumbersForm
            title="Закрытие периода"
            fields={[
              {
                name: 'closing_days',
                label: 'Срок закрытия, дней',
                hint: 'Столько дней после конца месяца, квартала и года в лист ещё вносят проводки. До этого период помечен «не закрыт» и не входит в итоги дашборда. 0 — закрыт сразу',
              },
            ]}
            values={{ closing_days: data.closing_days }}
            toPatch={(v) => v}
          />
          <NumbersForm
            title="Отчёт ОПиУ"
            fields={[
              { name: 'default_months', label: 'Месяцев по умолчанию', hint: 'Столько колонок открывается, пока период не выбран' },
              { name: 'max_columns', label: 'Колонок не больше', hint: 'Потолок для одного отчёта' },
            ]}
            values={data.pnl}
            toPatch={(pnl) => ({ pnl })}
          />
          <NumbersForm
            title="Вход на сайт"
            fields={[
              { name: 'session_ttl_days', label: 'Срок сессии, дней', hint: 'Отсчитывается от последнего посещения' },
              { name: 'login_max_failures', label: 'Неудачных попыток подряд', hint: 'После них вход под этим логином с этого адреса закрывается' },
              { name: 'login_window_minutes', label: 'Запрет на вход, минут', hint: 'За это же время считаются неудачные попытки' },
              { name: 'min_password_length', label: 'Длина пароля, символов', hint: 'Не короче. Проверяется у новых паролей, прежние продолжают работать' },
            ]}
            values={data.auth}
            toPatch={(auth) => ({ auth })}
          />
          <ExcludedItemsForm items={data.items} />
        </>
      )}
    </Card>
  )
}

function Section({ title, onSubmit, error, pending, children }: {
  title: string
  onSubmit: () => Promise<void>
  error: unknown
  pending: boolean
  children: ReactNode
}) {
  return (
    <form
      className="settings-section"
      aria-label={title}
      noValidate
      onSubmit={(e) => {
        e.preventDefault()
        void onSubmit()
      }}
    >
      <h2 className="settings-section__title">{title}</h2>
      {children}
      {!!error && <ErrorAlert error={error} />}
      <Button variant="primary" type="submit" loading={pending}>
        Сохранить
      </Button>
    </form>
  )
}

// Границы значений знает только сервер, его ответ и показывается: вторая копия здесь разошлась бы.
const whole = z.string().trim().regex(/^\d{1,6}$/, 'Целое число')

type Numbers<K extends string> = Record<K, number>
type Texts<K extends string> = Record<K, string>

/** Блок из числовых полей. */
function NumbersForm<K extends string>({ title, fields, values, toPatch }: {
  title: string
  fields: { name: K; label: string; hint: string }[]
  values: Numbers<K>
  toPatch: (values: Numbers<K>) => SettingsPatch
}) {
  const update = useUpdateSettings()
  const texts = mapValues(fields, (name) => String(values[name]))
  const { control, handleSubmit, reset } = useForm<Texts<K>>({
    resolver: zodResolver(z.object(mapValues(fields, () => whole))) as never,
    defaultValues: texts as DefaultValues<Texts<K>>,
    // Свежий ответ сервера обновляет поля, которых человек не трогал: иначе блок, открытый
    // из кеша, вернул бы прежнее значение поверх чужой правки.
    values: texts,
    resetOptions: { keepDirtyValues: true },
  })

  const submit = handleSubmit((v) =>
    update.mutate(toPatch(mapValues(fields, (name) => Number(v[name]))), {
      onSuccess: () => {
        reset(v)
        toast.success(`Сохранено: ${title}`)
      },
    }),
  )

  return (
    <Section title={title} onSubmit={submit} error={update.error} pending={update.isPending}>
      <div className="settings-section__fields">
        {fields.map((f) => (
          <TextField key={f.name} control={control} name={f.name as unknown as FieldPath<Texts<K>>} label={f.label} hint={f.hint} inputMode="numeric" autoComplete="off" />
        ))}
      </div>
    </Section>
  )
}

function mapValues<K extends string, V>(fields: { name: K }[], value: (name: K) => V): Record<K, V> {
  return Object.fromEntries(fields.map((f) => [f.name, value(f.name)])) as Record<K, V>
}

function ExcludedItemsForm({ items }: { items: Settings['items'] }) {
  const update = useUpdateSettings()
  const excluded = items.filter((i) => i.excluded).map((i) => i.name)
  const { control, handleSubmit, reset } = useForm({
    defaultValues: { excluded },
    values: { excluded },
    resetOptions: { keepDirtyValues: true },
  })
  const { field } = useController({ control, name: 'excluded' })

  const submit = handleSubmit((v) =>
    update.mutate(
      { excluded_items: v.excluded },
      {
        onSuccess: () => {
          reset(v)
          toast.success('Сохранено: Сводка бота')
        },
      },
    ),
  )

  return (
    <Section title="Сводка бота" onSubmit={submit} error={update.error} pending={update.isPending}>
      <p className="ui-muted">
        Отмеченные статьи не входят в сводку по закрытым периодам. Отмечайте внутреннее движение денег: без отметки оно задвоит итоги. На ОПиУ и
        дашборд не влияет.
      </p>
      <Checkboxes
        label="Статьи вне сводки"
        value={field.value}
        onChange={field.onChange}
        options={items.map((i) => ({ value: i.name, label: i.name }))}
        allowEmpty
      />
    </Section>
  )
}
