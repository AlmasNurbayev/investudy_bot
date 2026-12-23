import { useState } from 'react'

import type { PnlStructure } from '@/api'
import { Button, Loading } from '@/ui/Button'
import { Alert, Card, ErrorAlert } from '@/ui/Card'
import { Select } from '@/ui/Select'

import { addLine, assign, editLine, EXCLUDED, isChanged, itemOrder, itemsOf, moveLine, removeLine, toBody, toDraft, UNMAPPED, type Draft, type DraftLine } from './draft'
import { PreviewPanel } from './PreviewPanel'
import { usePreview, useSaveStructure, useStructure } from './queries'

export default function StructurePage() {
  const { data, error } = useStructure()
  if (data) return <Editor key={data.version} saved={data} />
  return (
    <Card title="Структура ОПиУ">
      {error ? <ErrorAlert error={error} /> : <Loading />}
    </Card>
  )
}

function Editor({ saved }: { saved: PnlStructure }) {
  const [initial] = useState(() => toDraft(saved))
  const [draft, setDraft] = useState(initial)
  const preview = usePreview()
  const save = useSaveStructure()
  const changed = isChanged(draft, initial)

  // Предпросмотр относится к тому, что на экране: после любой правки его надо повторить.
  const change = (next: Draft) => {
    setDraft(next)
    preview.reset()
    save.reset()
  }

  const body = toBody(draft, saved.version)
  const unmapped = itemsOf(draft, UNMAPPED)
  // По сохранённым строкам, а не по набранному номеру: «1» на пути к «1.4» строку не защищает.
  const locked = initial.lines.filter((l) => saved.locked.includes(l.code)).map((l) => l.key)
  const error = preview.error ?? save.error

  return (
    <div className="structure">
      <Card title="Структура ОПиУ">
        <p className="ui-muted">
          Строки месячного, квартального и годового отчёта и статьи, из которых они складываются. Правка меняет отчёт у всех, поэтому сначала посмотрите,
          что изменится. На строки {saved.locked.join(', ')} опираются доступ ролей, дашборд и страница «Подразделение»: удалить их и сменить им номер нельзя.
        </p>
        <LinesTable draft={draft} locked={locked} onChange={change} />
        <AddLine draft={draft} onChange={change} />
      </Card>

      <Card title="Статьи">
        <p className="ui-muted">
          Каждая статья входит в один раздел. Исключённые в отчёт не попадают намеренно, это внутреннее движение денег.
        </p>
        {unmapped.length > 0 && (
          <Alert tone="warning" title="Есть неразмеченные статьи">
            Их суммы не входят в отчёт: {unmapped.join(', ')}
          </Alert>
        )}
        <ItemsTable draft={draft} order={itemOrder(initial)} onChange={change} />
      </Card>

      <Card title="Что изменится">
        {!changed && <p className="ui-muted">Пока ничего не изменено.</p>}
        {error && <ErrorAlert error={error} />}
        {changed && preview.data && <PreviewPanel preview={preview.data} />}
        {changed && (
          <div className="ui-actions">
            <Button onPress={() => change(initial)}>Отменить правки</Button>
            {preview.data ? (
              <Button variant="primary" loading={save.isPending} onPress={() => save.mutate(body)}>
                Сохранить
              </Button>
            ) : (
              <Button variant="primary" loading={preview.isPending} onPress={() => preview.mutate(body)}>
                Показать изменения
              </Button>
            )}
          </div>
        )}
      </Card>
    </div>
  )
}

const expandOptions = [
  { value: '', label: 'Без раскрытия' },
  { value: 'division', label: 'Подразделение' },
  { value: 'sub_item', label: 'Подстатья' },
  { value: 'division,sub_item', label: 'Подразделение → подстатья' },
  { value: 'sub_item,division', label: 'Подстатья → подразделение' },
]

/** locked — key защищённых строк. */
function LinesTable({ draft, locked, onChange }: { draft: Draft; locked: string[]; onChange: (d: Draft) => void }) {
  return (
    <div className="ui-table-wrap">
      <table className="ui-table structure-lines">
        <thead>
          <tr>
            <th>Номер</th>
            <th>Название</th>
            <th>Из чего складывается</th>
            <th>Раскрытие</th>
            <th aria-label="Действия" />
          </tr>
        </thead>
        <tbody>
          {draft.lines.map((line, i) => (
            <LineRow
              key={line.key}
              line={line}
              items={itemsOf(draft, line.key)}
              locked={locked.includes(line.key)}
              first={i === 0}
              last={i === draft.lines.length - 1}
              onEdit={(c) => onChange(editLine(draft, line.key, c))}
              onMove={(by) => onChange(moveLine(draft, line.key, by))}
              onRemove={() => onChange(removeLine(draft, line.key))}
            />
          ))}
        </tbody>
      </table>
    </div>
  )
}

function LineRow({ line, items, locked, first, last, onEdit, onMove, onRemove }: {
  line: DraftLine
  items: string[]
  locked: boolean
  first: boolean
  last: boolean
  onEdit: (change: Partial<DraftLine>) => void
  onMove: (by: -1 | 1) => void
  onRemove: () => void
}) {
  const total = line.kind === 'total'
  const name = line.title || 'новая строка'

  return (
    <tr className={total ? 'structure-total' : undefined}>
      <td>
        {locked ? (
          <span className="structure-code" title="Номер не меняется: на строку опираются доступ ролей, дашборд или страница «Подразделение»">
            {line.code}
          </span>
        ) : (
          <input
            className="ui-input structure-code"
            aria-label={`Номер: ${name}`}
            value={line.code}
            placeholder="7.1"
            onChange={(e) => onEdit({ code: e.target.value })}
          />
        )}
      </td>
      <td>
        <input className="ui-input" aria-label={`Название: ${line.code || name}`} value={line.title} onChange={(e) => onEdit({ title: e.target.value })} />
      </td>
      <td>{total ? <span className="ui-muted">Итог: все разделы выше</span> : items.join(', ') || <span className="ui-muted">Статей нет</span>}</td>
      <td>
        {!total && (
          <Select
            label={`Раскрытие: ${name}`}
            hideLabel
            value={line.expand.join(',')}
            onChange={(v) => onEdit({ expand: (v ? v.split(',') : []) as DraftLine['expand'] })}
            options={expandOptions}
          />
        )}
      </td>
      <td className="ui-table__actions">
        <Button size="sm" aria-label={`Выше: ${name}`} isDisabled={first} onPress={() => onMove(-1)}>
          ↑
        </Button>
        <Button size="sm" aria-label={`Ниже: ${name}`} isDisabled={last} onPress={() => onMove(1)}>
          ↓
        </Button>
        <Button size="sm" variant="danger" aria-label={`Удалить: ${name}`} isDisabled={locked} onPress={onRemove}>
          Удалить
        </Button>
      </td>
    </tr>
  )
}

function AddLine({ draft, onChange }: { draft: Draft; onChange: (d: Draft) => void }) {
  const [chosen, setChosen] = useState('')
  const after = draft.lines.some((l) => l.key === chosen) ? chosen : draft.lines.at(-1)!.key

  return (
    <div className="structure-add">
      <Select label="Новая строка после" value={after} onChange={setChosen} options={draft.lines.map((l) => ({ value: l.key, label: lineLabel(l) }))} />
      <Button onPress={() => onChange(addLine(draft, after, 'section'))}>Добавить раздел</Button>
      <Button onPress={() => onChange(addLine(draft, after, 'total'))}>Добавить итог</Button>
    </div>
  )
}

function lineLabel(l: DraftLine): string {
  return `${l.code} ${l.title}`.trim() || 'Новая строка'
}

/** Порядок — по сохранённой структуре: при выборе раздела строка не убегает из-под руки. */
function ItemsTable({ draft, order, onChange }: { draft: Draft; order: string[]; onChange: (d: Draft) => void }) {
  const groups = [
    { title: 'Вне отчёта', options: [{ value: EXCLUDED, label: 'Исключена из отчёта' }, { value: UNMAPPED, label: 'Не размечена' }] },
    { title: 'Разделы', options: draft.lines.filter((l) => l.kind === 'section').map((l) => ({ value: l.key, label: lineLabel(l) })) },
  ]

  return (
    <div className="ui-table-wrap">
      <table className="ui-table structure-items" aria-label="Статьи по разделам">
        <thead>
          <tr>
            <th>Статья</th>
            <th>Раздел отчёта</th>
          </tr>
        </thead>
        <tbody>
          {order.map((name) => {
            const target = draft.items[name] ?? UNMAPPED
            return (
              <tr key={name} className={target === EXCLUDED || target === UNMAPPED ? `structure-item--${target}` : undefined}>
                <th scope="row">{name}</th>
                <td>
                  <Select label={`Раздел статьи ${name}`} hideLabel value={target} onChange={(v) => onChange(assign(draft, name, v))} groups={groups} />
                </td>
              </tr>
            )
          })}
        </tbody>
      </table>
    </div>
  )
}
