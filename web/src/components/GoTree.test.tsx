import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import type { ReactNode } from 'react'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Entry, GoTreeMe, GoTreePreview, Setting } from '../api/client'
import { I18nProvider } from '../i18n'
import { Journal } from '../pages/Journal'
import { EntryCard } from './EntryCard'
import { GoTreeSelf } from './GoTreeSelf'
import { GoTreeSend } from './GoTreeSend'
import { ServiceSettings } from './ServiceSettings'

function wrapper({ children }: { children: ReactNode }) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return (
    <I18nProvider>
      <QueryClientProvider client={qc}>
        <MemoryRouter>{children}</MemoryRouter>
      </QueryClientProvider>
    </I18nProvider>
  )
}

const json = (v: unknown, status = 200) =>
  new Response(JSON.stringify(v), { status, headers: { 'Content-Type': 'application/json' } })

const entry: Entry = {
  id: 7,
  userId: 1,
  author: 'Oma Hilde',
  shared: false,
  recordedAt: '2026-12-11T12:42:05Z',
  spokenAt: '2026-12-11T12:42:05Z',
  createdAt: '2026-12-11T12:42:10Z',
  updatedAt: '2026-12-11T12:43:00Z',
  status: 'confirmed',
  error: '',
  audioMime: 'audio/webm',
  durationSeconds: 75,
  transcript: 'Als Kind in Breslau …',
  prompt: '',
  title: 'Kindheit in Breslau',
  text: 'Als Kind in Breslau …',
  mood: 'positive',
  family: true,
  suggestedMood: 'positive',
  suggestedFamily: true,
  confirmedAt: '2026-12-11T12:44:00Z',
  persons: [],
  kind: 'memory',
  period: 'ABT 1940',
  places: [],
  topics: [],
  photos: [],
  suggestedKind: 'memory',
  suggestedPeriod: 'ABT 1940',
  suggestedPlaces: [],
  suggestedTopics: [],
  suggestedPersons: null,
}

const person = (id: number, name: string) => ({ id, name, sex: 'F', birthDate: '', deathDate: '' })

const preview: GoTreePreview = {
  title: 'Kindheit in Breslau',
  date: 'ABT 1940',
  kind: 'memory',
  mood: 'positive',
  privacy: 'private',
  author: person(1, 'Hilde Weber'),
  mentions: [
    {
      name: 'Gertrud',
      relation: 'great-grandmother',
      candidates: [person(2, 'Gertrud Alt')],
      others: [person(3, 'Gertrud Jung')],
      selected: 2,
      source: 'match',
    },
    { name: '', relation: 'grandfather', candidates: [], others: [], selected: 0, source: '' },
  ],
  sent: null,
}

describe('GoTree', () => {
  let me: GoTreeMe
  let calls: { method: string; path: string; body?: unknown }[]
  let answer: (method: string, path: string) => Response | undefined
  beforeEach(() => {
    localStorage.clear()
    me = { configured: true, person: { id: 1, name: 'Hilde Weber' } }
    calls = []
    answer = () => undefined
    vi.stubGlobal(
      'fetch',
      vi.fn(async (path: string, init?: RequestInit) => {
        const method = init?.method ?? 'GET'
        calls.push({ method, path, body: init?.body ? JSON.parse(String(init.body)) : undefined })
        const custom = answer(method, path)
        if (custom) return custom
        if (path === '/api/me/gotree') return json(me)
        return json({ error: 'not found', code: 'not_found' }, 404)
      }),
    )
  })
  afterEach(() => vi.unstubAllGlobals())

  it('lets the account find and pick itself', async () => {
    me = { configured: true, person: null }
    answer = (method, path) => {
      if (path.startsWith('/api/me/gotree/persons')) {
        return json([{ id: 4, name: 'Hilde Weber', sex: 'F', birthDate: '3 MAR 1950', deathDate: '' }])
      }
      if (method === 'PUT') return json({ configured: true, person: { id: 4, name: 'Hilde Weber' } })
    }
    render(<GoTreeSelf />, { wrapper })
    expect(await screen.findByText('Not chosen yet.')).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('Your name in GoTree'), { target: { value: 'Hil' } })
    fireEvent.click(screen.getByRole('button', { name: 'Search' }))
    fireEvent.click(await screen.findByRole('button', { name: 'I am Hilde Weber (1950–)' }))
    expect(await screen.findByText('You are Hilde Weber in GoTree.')).toBeInTheDocument()
    expect(calls.find((c) => c.method === 'PUT')?.body).toEqual({ personId: 4 })
    expect(calls.some((c) => c.path === '/api/me/gotree/persons?q=Hil')).toBe(true)
  })

  it('stays hidden while GoTree is not set up', async () => {
    me = { configured: false, person: null }
    const { container } = render(<GoTreeSend entry={entry} dirty={false} />, { wrapper })
    await waitFor(() => expect(calls.length).toBe(1))
    expect(container).toBeEmptyDOMElement()
  })

  it('asks to pick oneself before sending', async () => {
    me = { configured: true, person: null }
    render(<GoTreeSend entry={entry} dirty={false} />, { wrapper })
    expect(await screen.findByRole('link', { name: 'Choose now' })).toHaveAttribute('href', '/account?tab=people')
    expect(screen.queryByRole('button', { name: 'Send to GoTree' })).not.toBeInTheDocument()
  })

  it('previews the story and sends the people as chosen', async () => {
    answer = (method, path) => {
      if (path === '/api/entries/7/gotree' && method === 'GET') return json(preview)
      if (path === '/api/entries/7/gotree') {
        return json({ entry: { ...entry, gotree: { storyId: 9 } }, storyId: 9, audio: 'too_large' })
      }
    }
    render(<GoTreeSend entry={entry} dirty={false} />, { wrapper })
    expect(await screen.findByText(/every editor of the family tree can read it/)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Send to GoTree' }))

    const gertrud = await screen.findByLabelText('Gertrud (Great-grandmother)')
    expect(gertrud).toHaveValue('2')
    expect(screen.getByText('The only one in GoTree who fits.')).toBeInTheDocument()
    expect(screen.getByLabelText('Grandfather')).toHaveValue('0')
    expect(screen.getByText('Nobody in GoTree fits. Choose someone or leave the person out.')).toBeInTheDocument()
    expect(screen.getByText(/about 1940/i)).toBeInTheDocument()

    fireEvent.change(gertrud, { target: { value: '3' } })
    fireEvent.click(screen.getByRole('button', { name: 'Send' }))
    expect(await screen.findByRole('status')).toHaveTextContent(
      'Sent to GoTree, but without the recording: The recording was too large',
    )
    expect(calls.find((c) => c.method === 'POST')?.body).toEqual({
      persons: [
        { name: 'Gertrud', relation: 'great-grandmother', personId: 3 },
        { name: '', relation: 'grandfather', personId: 0 },
      ],
      overwrite: false,
    })
  })

  it('needs a confirmation to overwrite changes made in GoTree', async () => {
    answer = (method, path) => {
      if (path === '/api/entries/7/gotree' && method === 'GET') {
        return json({
          ...preview,
          mentions: [
            {
              name: 'Max',
              relation: 'son',
              candidates: [person(8, 'Max Weber')],
              others: [],
              selected: 0,
              source: 'sent',
            },
          ],
          sent: {
            storyId: 9,
            sentAt: '2026-12-12T10:00:00Z',
            audio: 'sent',
            changedHere: true,
            changedThere: true,
            goneThere: false,
          },
        })
      }
      if (path === '/api/entries/7/gotree') {
        return json(
          { error: 'GoTree cannot be reached', code: 'gotree_unreachable', params: { detail: 'timeout' } },
          502,
        )
      }
    }
    const sent = {
      ...entry,
      gotree: { storyId: 9, sentAt: '2026-12-12T10:00:00Z', changed: true, audio: 'sent' as const },
    }
    render(<GoTreeSend entry={sent} dirty={false} />, { wrapper })
    expect(
      await screen.findByText('You changed the entry since. Send it again to update the story.'),
    ).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Send to GoTree again' }))
    expect(await screen.findByText('Left out when you sent the entry last time.')).toBeInTheDocument()
    expect(screen.getByLabelText('Max (Son)')).toHaveValue('0')
    const send = await screen.findByRole('button', { name: 'Send' })
    expect(send).toBeDisabled()
    fireEvent.click(screen.getByLabelText('Overwrite the changes in GoTree'))
    fireEvent.click(send)
    expect(await screen.findByRole('alert')).toHaveTextContent('GoTree cannot be reached (timeout).')
    expect(calls.find((c) => c.method === 'POST')?.body).toMatchObject({ overwrite: true })
  })

  it('filters the diary for entries not yet in GoTree', async () => {
    answer = (_, path) => (path.startsWith('/api/entries?') ? json([]) : undefined)
    render(<Journal scope="mine" />, { wrapper })
    const chip = await screen.findByRole('button', { name: 'Not yet in GoTree' })
    fireEvent.click(chip)
    expect(chip).toHaveAttribute('aria-pressed', 'true')
    await waitFor(() => expect(calls.some((c) => c.path.includes('gotree=pending'))).toBe(true))
  })

  it('marks entries in GoTree and those changed since', () => {
    const { rerender } = render(
      <EntryCard entry={{ ...entry, gotree: { storyId: 9, sentAt: '', changed: false, audio: 'sent' } }} />,
      { wrapper },
    )
    expect(screen.getByText('In GoTree')).toBeInTheDocument()
    rerender(<EntryCard entry={{ ...entry, gotree: { storyId: 9, sentAt: '', changed: true, audio: 'sent' } }} />)
    expect(screen.getByText('Changed since sent')).toBeInTheDocument()
  })

  it('tests the GoTree connection and explains the answer', async () => {
    const settings: Setting[] = ['gotreeUrl', 'gotreeToken'].map((name) => ({
      name,
      value: '',
      default: '',
      overridden: false,
      secret: name === 'gotreeToken',
      set: false,
      defaultSet: false,
    }))
    answer = (method, path) => {
      if (path === '/api/settings') return json(settings)
      if (path === '/api/settings/test/gotree') {
        return json({ ok: false, detail: 'read only', seconds: 0.2, code: 'gotree_read_only' })
      }
      if (method === 'POST') return json({ ok: true, detail: '', seconds: 0.1 })
    }
    render(<ServiceSettings />, { wrapper })
    expect(await screen.findByLabelText('API token')).toHaveAttribute('type', 'password')
    const tests = screen.getAllByRole('button', { name: 'Test connection' })
    fireEvent.click(tests[2] as HTMLElement)
    expect(await screen.findByText(/The GoTree token may only read/)).toHaveTextContent('✗')
  })
})
