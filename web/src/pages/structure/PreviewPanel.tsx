import type { PnlLineChange, PnlStructurePreview } from '@/api'
import { formatMoneyShort } from '@/money'
import { roleTitle } from '@/roles'
import { Alert, Tag } from '@/ui/Card'

export function PreviewPanel({ preview: p }: { preview: PnlStructurePreview }) {
  const unmapped: PnlLineChange = {
    code: '', title: 'Не размечено, вне отчёта', kind: 'section', status: 'same', before: p.unmapped_before, after: p.unmapped_after,
  }
  const rows = [...p.lines, unmapped].filter((l) => l.status !== 'same' || l.before.some((v, i) => v !== l.after[i]))

  return (
    <>
      {p.access.length > 0 && (
        <Alert tone="warning" title="Изменится, кто что видит">
          <ul className="ui-alert__list">
            {p.access.flatMap((a) => [
              a.opened.length > 0 && <li key={`${a.role}+`}>{roleTitle(a.role)} начнёт видеть статьи: {a.opened.join(', ')}</li>,
              a.closed.length > 0 && <li key={`${a.role}-`}>{roleTitle(a.role)} перестанет видеть статьи: {a.closed.join(', ')}</li>,
            ])}
          </ul>
        </Alert>
      )}
      {!p.has_figures && (
        <Alert tone="info" title="Суммы не показаны">
          У вас нет роли с доступом к отчёту, или данные ещё не загружены.
        </Alert>
      )}
      {p.limited && (
        <Alert tone="info" title="Показаны не все строки">
          Суммы — до границы вашей роли. Ниже неё отчёт тоже мог измениться.
        </Alert>
      )}
      {p.has_figures && rows.length === 0 && <p>Суммы в отчёте не изменятся.</p>}
      {rows.length > 0 && <Figures years={p.years} rows={rows} />}
    </>
  )
}

function Figures({ years, rows }: { years: number[]; rows: PnlLineChange[] }) {
  return (
    <>
      <p className="ui-muted">Строки, которые изменятся, за год целиком, в тенге.</p>
      <div className="ui-table-wrap">
        <table className="ui-table structure-figures" aria-label="Изменения в отчёте">
          <thead>
            <tr>
              <th rowSpan={2}>Строка</th>
              {years.map((y) => (
                <th key={y} colSpan={2} scope="colgroup">
                  {y}
                </th>
              ))}
            </tr>
            <tr>
              {years.flatMap((y) => [<th key={`${y}-`}>Было</th>, <th key={`${y}+`}>Станет</th>])}
            </tr>
          </thead>
          <tbody>
            {rows.map((l) => (
              <tr key={`${l.status}-${l.code}`} className={l.kind === 'total' ? 'structure-total' : undefined}>
                <th scope="row">
                  {l.code} {l.title} {l.status === 'added' && <Tag tone="success">Новая</Tag>}
                  {l.status === 'removed' && <Tag tone="error">Удалена</Tag>}
                </th>
                {years.flatMap((y, i) => {
                  const before = l.before[i] ?? ''
                  const after = l.after[i] ?? ''
                  return [
                    <td key={`${y}-`}>{formatMoneyShort(before)}</td>,
                    <td key={`${y}+`} className={before === after ? undefined : 'structure-changed'}>
                      {formatMoneyShort(after)}
                    </td>,
                  ]
                })}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </>
  )
}
