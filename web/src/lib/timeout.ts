/**
 * A signal that aborts with a TimeoutError after ms, or earlier with the given
 * signal. Built by hand because AbortSignal.any and AbortSignal.timeout are
 * missing before Safari 17.4, where the auth check would otherwise always
 * fail.
 */
export function withTimeout(signal: AbortSignal, ms: number): AbortSignal {
  const c = new AbortController()
  const timer = setTimeout(() => c.abort(new DOMException('The request timed out.', 'TimeoutError')), ms)
  const forward = () => c.abort(signal.reason)
  if (signal.aborted) forward()
  else signal.addEventListener('abort', forward, { once: true })
  c.signal.addEventListener('abort', () => {
    clearTimeout(timer)
    signal.removeEventListener('abort', forward)
  })
  return c.signal
}
