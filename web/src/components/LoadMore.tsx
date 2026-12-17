import { useEffect, useRef } from 'react'

/**
 * Calls onVisible when the end of a list comes near the bottom of the screen,
 * so the next page is there before the reader reaches it.
 */
export function LoadMore({ onVisible, loading, label }: { onVisible: () => void; loading: boolean; label: string }) {
  const ref = useRef<HTMLDivElement>(null)
  const latest = useRef(onVisible)
  latest.current = onVisible
  useEffect(() => {
    const el = ref.current
    if (!el || typeof IntersectionObserver === 'undefined') return
    const observer = new IntersectionObserver((seen) => seen.some((s) => s.isIntersecting) && latest.current(), {
      rootMargin: '0px 0px 1200px 0px',
    })
    observer.observe(el)
    return () => observer.disconnect()
  }, [])
  return (
    <div ref={ref} className="min-h-11 py-3 text-center text-sm text-muted" aria-live="polite">
      {loading ? label : null}
    </div>
  )
}
