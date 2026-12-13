import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import type { ReactNode } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { GroupMember, KnownPerson, PersonGroup } from '../api/client'
import { I18nProvider } from '../i18n'
import { KnownPeople } from './KnownPeople'

function wrapper({ children }: { children: ReactNode }) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return (
    <I18nProvider>
      <QueryClientProvider client={qc}>{children}</QueryClientProvider>
    </I18nProvider>
  )
}

const json = (v: unknown, status = 200) =>
  new Response(JSON.stringify(v), { status, headers: { 'Content-Type': 'application/json' } })

const at = '2026-12-12T10:00:00Z'

describe('KnownPeople', () => {
  let people: KnownPerson[]
  let groups: PersonGroup[]
  let calls: string[]
  let bodies: unknown[]
  beforeEach(() => {
    localStorage.clear()
    calls = []
    bodies = []
    groups = []
    people = [
      { key: 'greta', name: 'Greta', relation: 'daughter', count: 3, updatedAt: at },
      { key: 'oma gertrud', name: 'Gertrud', relation: 'great-grandmother', count: 1, updatedAt: at },
      { key: 'papa', name: '', relation: 'father', count: 2, updatedAt: at },
    ]
    vi.stubGlobal(
      'fetch',
      vi.fn(async (path: string, init?: RequestInit) => {
        calls.push(`${init?.method ?? 'GET'} ${path}`)
        if (path.startsWith('/api/me/groups')) {
          const key = decodeURIComponent(path.split('/').pop() ?? '')
          const group = groups.find((g) => g.key === key)
          if (init?.method !== 'GET' && !group) {
            return json({ error: 'no such remembered group', code: 'unknown_group', params: { key } }, 404)
          }
          if (init?.method === 'DELETE') {
            groups = groups.filter((g) => g.key !== key)
            return json({ deleted: true })
          }
          if (init?.method === 'PUT' && group) {
            const body = JSON.parse(String(init.body)) as { members: GroupMember[] }
            bodies.push(body)
            if (body.members.some((m) => !m.name && m.relation === 'unknown')) {
              return json({ error: 'empty', code: 'group_member_empty', params: { mention: key, number: 3 } }, 400)
            }
            group.members = body.members
            return json(group)
          }
          return json(groups)
        }
        if (init?.method === 'DELETE') {
          const key = decodeURIComponent(path.split('/').pop() ?? '')
          if (!people.some((p) => p.key === key)) {
            return json({ error: 'no such remembered person', code: 'unknown_person_memory', params: { key } }, 404)
          }
          people = people.filter((p) => p.key !== key)
          return json({ deleted: true })
        }
        return json(people)
      }),
    )
  })
  afterEach(() => vi.unstubAllGlobals())

  it('lists the remembered people with relation and count', async () => {
    render(<KnownPeople />, { wrapper })
    expect(await screen.findByText('Greta: Daughter')).toBeInTheDocument()
    expect(screen.getByText('oma gertrud → Gertrud: Great-grandmother')).toBeInTheDocument()
    expect(screen.getByText('papa: Father')).toBeInTheDocument()
    expect(screen.getByText('confirmed 3 times')).toBeInTheDocument()
    expect(screen.getByText('confirmed once')).toBeInTheDocument()
  })

  it('forgets a person', async () => {
    render(<KnownPeople />, { wrapper })
    fireEvent.click(await screen.findByRole('button', { name: 'Forget oma gertrud → Gertrud' }))
    await waitFor(() => expect(screen.queryByText(/Gertrud/)).not.toBeInTheDocument())
    expect(calls).toContain('DELETE /api/me/people/oma%20gertrud')
    expect(screen.getByText('Greta: Daughter')).toBeInTheDocument()
  })

  it('shows a translated error', async () => {
    localStorage.setItem('tagebuch.language', 'de')
    render(<KnownPeople />, { wrapper })
    const button = await screen.findByRole('button', { name: 'papa vergessen' })
    people = people.filter((p) => p.key !== 'papa')
    fireEvent.click(button)
    expect(await screen.findByRole('alert')).toHaveTextContent('„papa“ ist nicht (mehr) gemerkt.')
  })

  it('says when nothing is remembered', async () => {
    people = []
    render(<KnownPeople />, { wrapper })
    expect(await screen.findByText(/Nothing remembered yet/)).toBeInTheDocument()
  })

  describe('groups', () => {
    beforeEach(() => {
      groups = [
        {
          key: 'die kinder',
          members: [
            { name: 'Greta', relation: 'daughter' },
            { name: 'Max', relation: 'son' },
          ],
          count: 2,
          updatedAt: at,
        },
        {
          key: 'oma und opa',
          members: [
            { name: '', relation: 'grandmother' },
            { name: 'Karl', relation: 'grandfather' },
          ],
          count: 1,
          updatedAt: at,
        },
      ]
    })

    it('lists the groups with their members', async () => {
      render(<KnownPeople />, { wrapper })
      expect(await screen.findByText('die kinder → Greta (Daughter), Max (Son)')).toBeInTheDocument()
      expect(screen.getByText('oma und opa → Grandmother, Karl (Grandfather)')).toBeInTheDocument()
      expect(screen.getAllByText('confirmed 2 times')).toHaveLength(2)
    })

    it('forgets a group', async () => {
      render(<KnownPeople />, { wrapper })
      fireEvent.click(await screen.findByRole('button', { name: 'Forget the group die kinder' }))
      await waitFor(() => expect(screen.queryByText(/die kinder →/)).not.toBeInTheDocument())
      expect(calls).toContain('DELETE /api/me/groups/die%20kinder')
    })

    it('edits a group', async () => {
      render(<KnownPeople />, { wrapper })
      fireEvent.click(await screen.findByRole('button', { name: 'Edit the group die kinder' }))
      const relations = screen.getAllByRole('combobox', { name: 'Relation' })
      fireEvent.change(relations[1] as HTMLElement, { target: { value: 'grandson' } })
      fireEvent.click(screen.getByRole('button', { name: 'Remove person 1' }))
      fireEvent.click(screen.getByRole('button', { name: '+ Add person' }))
      fireEvent.click(screen.getByRole('button', { name: 'Save' }))
      expect(await screen.findByRole('alert')).toHaveTextContent('Person 3 of “die kinder” needs a name or a relation.')

      fireEvent.change(screen.getAllByRole('textbox', { name: 'Name' })[1] as HTMLElement, {
        target: { value: 'Tom' },
      })
      fireEvent.click(screen.getByRole('button', { name: 'Save' }))
      expect(await screen.findByText('die kinder → Max (Grandson), Tom (Relation unknown)')).toBeInTheDocument()
      expect(calls).toContain('PUT /api/me/groups/die%20kinder')
      expect(bodies.at(-1)).toEqual({
        members: [
          { name: 'Max', relation: 'grandson' },
          { name: 'Tom', relation: 'unknown' },
        ],
      })
    })
  })
})
