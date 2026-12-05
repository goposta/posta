/** Short age of a timestamp for dense lists ("now", "4 min", "3 h", "2 d", then the date). */
export function relativeTime(iso: string | null | undefined, now = Date.now()): string {
  if (!iso) return '–'
  const then = new Date(iso)
  const secs = Math.round((now - then.getTime()) / 1000)
  if (secs < 0) return then.toLocaleString(undefined, { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' })
  if (secs < 60) return 'now'
  const mins = Math.floor(secs / 60)
  if (mins < 60) return `${mins} min`
  const hours = Math.floor(mins / 60)
  if (hours < 24) return `${hours} h`
  const days = Math.floor(hours / 24)
  if (days < 7) return `${days} d`
  const sameYear = then.getFullYear() === new Date(now).getFullYear()
  return then.toLocaleDateString(undefined, { month: 'short', day: 'numeric', year: sameYear ? undefined : 'numeric' })
}

export function absoluteTime(iso: string | null | undefined): string {
  if (!iso) return ''
  return new Date(iso).toLocaleString(undefined, { timeZoneName: 'short' })
}
