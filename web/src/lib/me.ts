import { createContext, useContext } from 'react'
import type { User } from '../api/client'

export const MeContext = createContext<User | null>(null)

/** The logged-in account; only used below the login gate. */
export function useMe(): User {
  const me = useContext(MeContext)
  if (!me) throw new Error('useMe outside of a logged-in page')
  return me
}
