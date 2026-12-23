// Суммы приходят десятичными строками («-1234567.89») и в Number не переводятся: у него не
// хватает точности на большие суммы с копейками.
const GROUP = '\u00a0'

/** «1 234 567,89». Пустая строка — сумма не считалась, это не ноль. */
export function formatMoney(value: string): string {
  if (value === '') return '—'
  const [whole = '', frac = ''] = value.replace('-', '').split('.')
  return `${value.startsWith('-') ? '−' : ''}${group(whole)},${frac.padEnd(2, '0')}`
}

/** До целых тенге, половина — от нуля: «−1 234 568». */
export function formatMoneyShort(value: string): string {
  if (value === '') return '—'
  const [whole = '0', frac = ''] = value.replace('-', '').split('.')
  const rounded = BigInt(whole) + (frac >= '5' ? 1n : 0n)
  return `${value.startsWith('-') && rounded > 0n ? '−' : ''}${group(rounded.toString())}`
}

export function isZero(value: string): boolean {
  return /^-?[0.]+$/.test(value)
}

/**
 * Рост к прошлому году: «+12 %». null, если сравнивать не с чем или одна из сумм — убыток:
 * процент от отрицательного числа читался бы наоборот.
 */
export function growth(current: string, previous: string): string | null {
  const now = cents(current)
  const before = cents(previous)
  if (now < 0n || before <= 0n) return null
  const diff = (now - before) * 100n
  const half = diff < 0n ? -before / 2n : before / 2n
  const percent = (diff + half) / before
  return `${percent > 0n ? '+' : percent < 0n ? '−' : ''}${percent < 0n ? -percent : percent}${GROUP}%`
}

/** Доли сумм в их общем итоге: «66,2 %». Убыток доли не имеет — null, и в итог не входит. */
export function shares(values: readonly string[]): (string | null)[] {
  const parts = values.map(cents)
  const whole = parts.reduce((sum, v) => (v > 0n ? sum + v : sum), 0n)
  return parts.map((v) => {
    if (v <= 0n) return null
    // Десятые доли процента, половина — вверх.
    const tenths = (v * 2000n + whole) / (whole * 2n)
    return `${tenths / 10n},${tenths % 10n}${GROUP}%`
  })
}

/** Сумма в тиынах: в API у денег ровно два знака после точки. */
function cents(value: string): bigint {
  const [whole = '0', frac = ''] = value.split('.')
  return BigInt(whole + frac.padEnd(2, '0').slice(0, 2))
}

function group(digits: string): string {
  return digits.replace(/\B(?=(\d{3})+$)/g, GROUP)
}
