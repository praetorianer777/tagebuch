import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import type { ReactNode } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { User } from '../api/client'
import { I18nProvider } from '../i18n'
import { MeContext } from '../lib/me'
import { Account } from './Account'

const user = (isAdmin: boolean): User => ({
  id: 1,
  username: 'oma',
  displayName: 'Oma Hilde',
  isAdmin,
  createdAt: '2026-12-01T00:00:00Z',
  entries: 3,
})

function renderAs(me: User) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const wrapper = ({ children }: { children: ReactNode }) => (
    <I18nProvider>
      <QueryClientProvider client={qc}>
        <MeContext.Provider value={me}>{children}</MeContext.Provider>
      </QueryClientProvider>
    </I18nProvider>
  )
  return render(<Account />, { wrapper })
}

describe('Account', () => {
  let requested: string[]
  beforeEach(() => {
    localStorage.clear()
    requested = []
    vi.stubGlobal(
      'fetch',
      vi.fn(async (path: string) => {
        requested.push(path)
        return new Response('{}', { status: 404, headers: { 'Content-Type': 'application/json' } })
      }),
    )
  })
  afterEach(() => vi.unstubAllGlobals())

  it('shows known people to everyone but model accuracy only to admins', async () => {
    renderAs(user(false))
    expect(await screen.findByRole('heading', { name: 'Known people' })).toBeInTheDocument()
    expect(screen.queryByRole('heading', { name: 'Model accuracy' })).not.toBeInTheDocument()
    expect(requested).not.toContain('/api/stats/corrections')
  })

  it('shows model accuracy to admins', async () => {
    renderAs(user(true))
    expect(await screen.findByRole('heading', { name: 'Model accuracy' })).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Known people' })).toBeInTheDocument()
  })
})
