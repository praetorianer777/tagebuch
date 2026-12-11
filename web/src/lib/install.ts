import { useSyncExternalStore } from 'react'

interface BeforeInstallPromptEvent extends Event {
  prompt(): Promise<void>
}

export type InstallMode = 'installed' | 'prompt' | 'ios' | 'none'

/** How the app can be installed here: by the browser's prompt, by hand on iOS, or not at all. */
export function installMode(env: { standalone: boolean; ios: boolean; canPrompt: boolean }): InstallMode {
  if (env.standalone) return 'installed'
  if (env.canPrompt) return 'prompt'
  if (env.ios) return 'ios'
  return 'none'
}

/** iPadOS presents itself as a Mac, but a Mac has no touch screen. */
export function isIos(userAgent: string, maxTouchPoints: number) {
  return /iPhone|iPad|iPod/.test(userAgent) || (/Macintosh/.test(userAgent) && maxTouchPoints > 1)
}

export function isStandalone() {
  const nav = navigator as Navigator & { standalone?: boolean }
  if (nav.standalone === true) return true
  return typeof window.matchMedia === 'function' && window.matchMedia('(display-mode: standalone)').matches
}

let deferred: BeforeInstallPromptEvent | null = null
const listeners = new Set<() => void>()
const notify = () => {
  for (const l of listeners) l()
}

// Registered when the module loads: Chrome fires the event once, possibly
// before React has rendered anything.
if (typeof window !== 'undefined') {
  window.addEventListener('beforeinstallprompt', (e) => {
    e.preventDefault()
    deferred = e as BeforeInstallPromptEvent
    notify()
  })
  window.addEventListener('appinstalled', () => {
    deferred = null
    notify()
  })
}

const subscribe = (l: () => void) => {
  listeners.add(l)
  return () => listeners.delete(l)
}
const canPrompt = () => deferred !== null

export function useInstall() {
  const prompt = useSyncExternalStore(subscribe, canPrompt)
  const mode = installMode({
    standalone: isStandalone(),
    ios: isIos(navigator.userAgent, navigator.maxTouchPoints ?? 0),
    canPrompt: prompt,
  })
  const install = async () => {
    const e = deferred
    if (!e) return
    // The event can prompt only once.
    deferred = null
    notify()
    await e.prompt()
  }
  return { mode, install }
}

const dismissKey = 'tagebuch.installDismissed'

export function installDismissed() {
  return localStorage.getItem(dismissKey) === '1'
}

export function dismissInstall() {
  localStorage.setItem(dismissKey, '1')
}
