import type { User } from '../api/client'

const KEY = 'tagebuch.lastUser'

/**
 * The account last seen logged in on this device. It lets the installed app
 * open the recorder without a network; the session cookie still decides what
 * the server accepts.
 */
export function rememberUser(u: User) {
  const { id, username, displayName, isAdmin } = u
  try {
    localStorage.setItem(KEY, JSON.stringify({ id, username, displayName, isAdmin }))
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
