export type NoticeKind = 'info' | 'success' | 'warning' | 'error' | 'progress'
export type NoticeAction = { label: string; run(): void }
export type Notice = {
  message: string
  kind: NoticeKind
  progress?: { completed: number; total: number }
  actions?: NoticeAction[]
  persistent?: boolean
  onDismiss?(): void
}
export type Entry = Notice & { key: string; instance: number }

export function duration(notice: Notice): number | null {
  if (notice.persistent || notice.kind === 'progress') return null
  if (notice.kind === 'error' || notice.kind === 'warning') return 8000
  return 2000
}

function priority(notice: Notice) {
  if (notice.persistent) return 3
  if (notice.kind === 'error' || notice.kind === 'warning') return 2
  return notice.kind === 'progress' ? 0 : 1
}

// Only the viewport owns display time. A temporarily interrupted job stays live
// and can complete while an unrelated message is being shown.
export function createToastCenter() {
  const listeners = new Set<() => void>()
  const entries = new Map<string, Entry>()
  let sequence = 0
  let visible: Entry | null = null

  function publish() {
    let next: Entry | null = null
    for (const entry of entries.values()) {
      if (!next || priority(entry) > priority(next)) next = entry
    }
    if (visible === next) return
    visible = next
    listeners.forEach(notify => notify())
  }

  function put(key: string, notice: Notice) {
    const prev = entries.get(key)
    // The same progress bubble becomes its result without replaying the entrance animation.
    const instance = prev?.kind === 'progress' ? prev.instance : ++sequence
    const entry = { ...notice, key, instance }
    entries.set(key, entry)
    publish()
    return entry
  }

  function clear(key: string) {
    if (entries.delete(key)) publish()
  }

  function dismiss(entry: Entry) {
    if (entries.get(entry.key) !== entry) return
    clear(entry.key)
    entry.onDismiss?.()
  }

  function show(message: string, kind: Exclude<NoticeKind, 'progress'> = 'info') {
    const key = `message:${kind}:${message}`
    if (!entries.has(key)) put(key, { message, kind })
  }

  return {
    show, put, clear, dismiss,
    snapshot: () => visible,
    subscribe(notify: () => void) {
      listeners.add(notify)
      return () => { listeners.delete(notify) }
    },
  }
}
export type ToastCenter = ReturnType<typeof createToastCenter>
