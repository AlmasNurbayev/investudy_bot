// Черновик структуры ОПиУ. Статья привязана к строке, а не к её номеру: номер можно менять,
// и статьи уедут вместе с разделом.
import type { PnlStructure, PnlStructureDraft, PnlStructureLine } from '@/api'

export interface DraftLine extends Omit<PnlStructureLine, 'id'> {
  /** Своё имя строки на странице: у новых строк id ещё нет. */
  key: string
  id?: number
}

export const EXCLUDED = 'excluded'
export const UNMAPPED = 'unmapped'

export interface Draft {
  lines: DraftLine[]
  /** Статья → key раздела, EXCLUDED или UNMAPPED. */
  items: Record<string, string>
}

export function toDraft(s: PnlStructure): Draft {
  const lines = s.lines.map(({ id, ...l }) => ({ ...l, id, key: `line-${id}` }))
  const keys = new Map(lines.map((l) => [l.code, l.key]))
  return {
    lines,
    items: Object.fromEntries(s.items.map((i) => [i.name, i.status === 'section' ? (keys.get(i.section ?? '') ?? UNMAPPED) : i.status])),
  }
}

export function toBody(d: Draft, version: string): PnlStructureDraft {
  const codes = new Map(d.lines.map((l) => [l.key, l.code]))
  return {
    version,
    lines: d.lines.map(({ id, code, title, kind, expand }) => ({ id, code, title, kind, expand })),
    items: Object.entries(d.items).map(([name, target]) =>
      target === EXCLUDED || target === UNMAPPED ? { name, status: target } : { name, status: 'section', section: codes.get(target) ?? '' },
    ),
  }
}

export function isChanged(a: Draft, b: Draft): boolean {
  return JSON.stringify(a) !== JSON.stringify(b)
}

export function editLine(d: Draft, key: string, change: Partial<Pick<DraftLine, 'code' | 'title' | 'expand'>>): Draft {
  return { ...d, lines: d.lines.map((l) => (l.key === key ? { ...l, ...change } : l)) }
}

export function moveLine(d: Draft, key: string, by: -1 | 1): Draft {
  const from = d.lines.findIndex((l) => l.key === key)
  const to = from + by
  if (from < 0 || to < 0 || to >= d.lines.length) return d
  const lines = [...d.lines]
  ;[lines[from], lines[to]] = [lines[to]!, lines[from]!]
  return { ...d, lines }
}

/** Новая строка — сразу под after. */
export function addLine(d: Draft, after: string, kind: DraftLine['kind']): Draft {
  const taken = new Set(d.lines.map((l) => l.key))
  let n = 1
  while (taken.has(`new-${n}`)) n++
  const at = d.lines.findIndex((l) => l.key === after) + 1
  return { ...d, lines: d.lines.toSpliced(at, 0, { key: `new-${n}`, code: '', title: '', kind, expand: [] }) }
}

/** Статьи удалённого раздела становятся неразмеченными: так их видно, а не потеряно. */
export function removeLine(d: Draft, key: string): Draft {
  return {
    lines: d.lines.filter((l) => l.key !== key),
    items: Object.fromEntries(Object.entries(d.items).map(([name, target]) => [name, target === key ? UNMAPPED : target])),
  }
}

export function assign(d: Draft, item: string, target: string): Draft {
  return { ...d, items: { ...d.items, [item]: target } }
}

export function itemsOf(d: Draft, target: string): string[] {
  return Object.keys(d.items).filter((name) => d.items[name] === target)
}

/** Статьи в порядке отчёта: сначала неразмеченные — ими надо заняться, в конце исключённые. */
export function itemOrder(d: Draft): string[] {
  return [UNMAPPED, ...d.lines.map((l) => l.key), EXCLUDED].flatMap((target) => itemsOf(d, target))
}
