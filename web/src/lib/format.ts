import { getLocale } from './i18n'

const units: [Intl.RelativeTimeFormatUnit, number][] = [
  ['second', 60],
  ['minute', 3600],
  ['hour', 86400],
]

/** "3 s ago", "5 min ago", "2 h ago" in the page's language, then the date. */
export function ago(iso: string, now = Date.now()): string {
  const s = Math.max(0, Math.round((now - new Date(iso).getTime()) / 1000))
  const rtf = new Intl.RelativeTimeFormat(getLocale(), { style: 'narrow', numeric: 'always' })
  let size = 1
  for (const [unit, limit] of units) {
    if (s < limit) return rtf.format(-Math.floor(s / size), unit)
    size = limit
  }
  return new Date(iso).toLocaleDateString(getLocale())
}

/** "2 hours", "90 minutes", "7 days" in the page's language: the largest unit that fits exactly. */
export function duration(seconds: number): string {
  const [unit, size] = seconds % 86400 === 0 ? ['day', 86400] : seconds % 3600 === 0 ? ['hour', 3600] : ['minute', 60]
  const n = Math.max(1, Math.round(seconds / size))
  return new Intl.NumberFormat(getLocale(), { style: 'unit', unit, unitDisplay: 'long' }).format(n)
}

/** "512 B", "1.4 KB", "1.0 MB". */
export function bytes(n: number): string {
  if (n < 1024) return `${n} B`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
  return `${(n / 1024 / 1024).toFixed(1)} MB`
}

/** The body pretty-printed when it is JSON, else as it is. */
export function prettyBody(body: string, contentType: string): string {
  if (!contentType.includes('json')) return body
  try {
    return JSON.stringify(JSON.parse(body), null, 2)
  } catch {
    return body
  }
}
