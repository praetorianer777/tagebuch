/** Why reminders cannot work in this browser; null when they can. */
export type PushProblem = 'unsupported' | 'denied' | null

export async function pushProblem(): Promise<PushProblem> {
  if (!window.isSecureContext || !('serviceWorker' in navigator) || !('PushManager' in window)) return 'unsupported'
  if (!('Notification' in window)) return 'unsupported'
  // No service worker in the Vite dev server.
  if (!(await navigator.serviceWorker.getRegistration())) return 'unsupported'
  return Notification.permission === 'denied' ? 'denied' : null
}

export async function currentSubscription(): Promise<PushSubscription | null> {
  const reg = await navigator.serviceWorker.getRegistration()
  return (await reg?.pushManager.getSubscription()) ?? null
}

/**
 * Asks for permission to show notifications. Must be called right in the
 * click handler: Safari only shows the prompt for a user gesture.
 */
export function requestPermission(): Promise<NotificationPermission> {
  return Notification.requestPermission()
}

function decodeKey(key: string): Uint8Array<ArrayBuffer> {
  const b64 = key.replace(/-/g, '+').replace(/_/g, '/')
  const bin = atob(b64 + '='.repeat((4 - (b64.length % 4)) % 4))
  return Uint8Array.from(bin, (c) => c.charCodeAt(0))
}

function sameKey(a: ArrayBuffer | null, b: Uint8Array): boolean {
  if (!a || a.byteLength !== b.length) return false
  const x = new Uint8Array(a)
  return x.every((v, i) => v === b[i])
}

/** Subscribes this browser to pushes signed with the server's key. */
export async function subscribe(publicKey: string): Promise<PushSubscription> {
  const reg = await navigator.serviceWorker.ready
  const key = decodeKey(publicKey)
  const existing = await reg.pushManager.getSubscription()
  if (existing && sameKey(existing.options.applicationServerKey, key)) return existing
  // A subscription for another key (an earlier server) cannot be reused.
  await existing?.unsubscribe()
  return reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: key })
}

export function timeZone(): string {
  return Intl.DateTimeFormat().resolvedOptions().timeZone
}
