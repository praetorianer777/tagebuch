import type { User } from '../api/client'

const KEY = 'tagebuch.lastUser'
const LOGOUT_KEY = 'tagebuch.logoutPending'

/**
 * The account last seen logged in on this device. It lets the installed app
 * open the recorder without a network; the session cookie still decides what
 * the server accepts.
 */
export function rememberUser(u: User) {
  const { id, username, displayName, isAdmin } = u
  try {
    localStorage.setItem(KEY, JSON.stringify({ id, username, displayName, isAdmin }))
    localStorage.removeItem(LOGOUT_KEY)
  } catch {}
}

export function rememberedUser(): User | null {
  try {
    const u = JSON.parse(localStorage.getItem(KEY) ?? 'null') as Partial<User> | null
    if (u && typeof u.id === 'number' && typeof u.username === 'string') {
      return {
        id: u.id,
        username: u.username,
        displayName: u.displayName ?? u.username,
        isAdmin: !!u.isAdmin,
        createdAt: '',
        entries: 0,
      }
    }
  } catch {}
  return null
}

export function forgetUser() {
  try {
    localStorage.removeItem(KEY)
  } catch {}
}

/**
 * A logout made without the server: the session cookie is HttpOnly, so only
 * the server can end it, and it is told as soon as it answers again.
 */
export function markLogoutPending() {
  try {
    localStorage.setItem(LOGOUT_KEY, '1')
  } catch {}
}

export function logoutPending(): boolean {
  try {
    return localStorage.getItem(LOGOUT_KEY) === '1'
  } catch {
    return false
  }
}

export function clearLogoutPending() {
  try {
    localStorage.removeItem(LOGOUT_KEY)
  } catch {}
}
