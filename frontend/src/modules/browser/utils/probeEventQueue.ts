export function createProbeEventQueue<T>(
  getKey: (item: T) => string,
  flushItems: (items: T[]) => void,
) {
  const pending = new Map<string, T>()
  let timer: number | null = null
  let disposed = false

  const flushPending = () => {
    timer = null
    if (disposed || pending.size === 0) return
    const items = Array.from(pending.values())
    pending.clear()
    flushItems(items)
  }

  const schedule = () => {
    if (timer !== null || disposed) return
    timer = window.setTimeout(flushPending, 16)
  }

  return {
    push(item: T) {
      if (disposed) return
      pending.set(getKey(item), item)
      schedule()
    },
    flush() {
      if (timer !== null) {
        window.clearTimeout(timer)
        timer = null
      }
      flushPending()
    },
    dispose() {
      disposed = true
      pending.clear()
      if (timer !== null) {
        window.clearTimeout(timer)
        timer = null
      }
    },
  }
}
