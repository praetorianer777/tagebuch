import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import type { ReactNode } from 'react'
import { MemoryRouter, Route, Routes } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Entry, EntryInput, KnownPerson } from '../api/client'
import { I18nProvider } from '../i18n'
import { MeContext } from '../lib/me'
import { EntryPage } from './EntryPage'

const memory: Entry = {
  id: 7,
  userId: 1,
  author: 'Oma Hilde',
  shared: false,
  recordedAt: '2026-12-11T12:42:05Z',
  spokenAt: '2026-12-11T12:42:05Z',
  createdAt: '2026-12-11T12:42:10Z',
  updatedAt: '2026-12-11T12:43:00Z',
  status: 'review',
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
  confirmedAt: null,
  persons: [],
  kind: 'memory',
  period: 'ABT 1940',
  places: ['Breslau'],
  topics: ['children', 'family', 'history'],
  photos: [],
  suggestedKind: 'memory',
  suggestedPeriod: 'ABT 1940',
  suggestedPlaces: ['Breslau'],
  suggestedTopics: ['children', 'family', 'history'],
  suggestedPersons: null,
}

const me = { id: 1, username: 'oma', displayName: 'Oma Hilde', isAdmin: false, createdAt: '', entries: 1 }

function renderEntry(entry: Entry) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const wrapper = ({ children }: { children: ReactNode }) => (
    <I18nProvider>
      <QueryClientProvider client={qc}>
        <MeContext.Provider value={me}>
          <MemoryRouter initialEntries={[`/entry/${entry.id}`]}>{children}</MemoryRouter>
        </MeContext.Provider>
      </QueryClientProvider>
    </I18nProvider>
  )
  return render(
    <Routes>
      <Route path="/entry/:id" element={<EntryPage />} />
    </Routes>,
    { wrapper },
  )
}

const known: KnownPerson[] = [
  { key: 'die kleine', name: 'Greta', relation: 'daughter', count: 1, updatedAt: '' },
  { key: 'greta', name: 'Greta', relation: 'daughter', count: 2, updatedAt: '' },
  { key: 'papa', name: '', relation: 'father', count: 1, updatedAt: '' },
]

const withKids: Entry = {
  ...memory,
  persons: [
    { mention: 'die Kinder', name: '', relation: 'child' },
    { mention: 'Papa', name: '', relation: 'father' },
    { mention: 'Oma Hilde', name: 'Hilde', relation: 'grandmother' },
  ],
  suggestedPersons: [
    { mention: 'die Kinder', name: '', relation: 'child' },
    { mention: 'Papa', name: '', relation: 'father' },
  ],
}

describe('EntryPage', () => {
  let sent: EntryInput[]
  let current: Entry
  beforeEach(() => {
    localStorage.clear()
    sent = []
    vi.stubGlobal(
      'fetch',
      vi.fn(async (path: string, init?: RequestInit) => {
        if (init?.method === 'PUT') {
          const input = JSON.parse(String(init.body)) as EntryInput
          sent.push(input)
          current = { ...current, ...input, updatedAt: `${current.updatedAt}+` }
        }
        const body = path === `/api/entries/${current.id}` ? current : path === '/api/me/people' ? known : []
        return new Response(JSON.stringify(body), { headers: { 'Content-Type': 'application/json' } })
      }),
    )
  })
  afterEach(() => vi.unstubAllGlobals())

  it('moves a diary entry to the day the text names', async () => {
    current = {
      ...memory,
      kind: 'diary',
      period: '',
      text: 'Gestern war Jürgen zu Besuch.',
      recordedAt: '2026-12-15T08:00:00Z',
      spokenAt: '2026-12-15T08:00:00Z',
    }
    renderEntry(current)
    expect(await screen.findByText(/The text says “Gestern”: Monday,? (14 December|December 14)\?/)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Use this date' }))
    expect(screen.queryByText(/The text says/)).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(sent).toHaveLength(1))
    expect(new Date(sent[0]?.recordedAt ?? '').getDate()).toBe(14)
    expect(await screen.findByText(/^Recorded /)).toBeInTheDocument()
  })

  it('edits kind, period, places and topics', async () => {
    current = memory
    renderEntry(memory)
    const memoryButton = await screen.findByRole('button', { name: 'Memory' })
    expect(memoryButton).toHaveAttribute('aria-pressed', 'true')
    expect(screen.getByText('Reads as: about 1940')).toBeInTheDocument()
    expect(screen.queryByText(/Suggestion: Diary/)).toBeNull()

    const period = screen.getByRole('textbox', { name: /When did it happen/ })
    fireEvent.change(period, { target: { value: 'BET 1960 AND 1969' } })
    expect(screen.getByText('Reads as: 1960–1969')).toBeInTheDocument()
    expect(screen.getByText(/Suggestion: about 1940/)).toBeInTheDocument()
    fireEvent.change(period, { target: { value: '1960-1969' } })
    expect(screen.getByText(/Not understood yet/)).toBeInTheDocument()
    fireEvent.change(period, { target: { value: 'bet 1960 and 1969' } })

    // Three topics are the most, so the others are disabled until one is taken off.
    expect(screen.getByRole('button', { name: 'Work' })).toBeDisabled()
    fireEvent.click(screen.getByRole('button', { name: 'Children' }))
    expect(screen.getByRole('button', { name: 'Children' })).toHaveAttribute('aria-pressed', 'false')
    fireEvent.click(screen.getByRole('button', { name: 'Travel' }))
    expect(screen.getByText(/Suggestion: Children, Family life, History/)).toBeInTheDocument()

    const newPlace = screen.getByRole('textbox', { name: 'New place' })
    fireEvent.change(newPlace, { target: { value: '  Riesen  gebirge ' } })
    fireEvent.keyDown(newPlace, { key: 'Enter' })
    expect(newPlace).toHaveValue('')
    fireEvent.change(newPlace, { target: { value: 'breslau' } })
    fireEvent.keyDown(newPlace, { key: 'Enter' })
    fireEvent.click(screen.getByRole('button', { name: 'Remove Breslau' }))
    expect(screen.getByText('Riesen gebirge')).toBeInTheDocument()
    expect(screen.getByText(/Suggestion: Breslau/)).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(sent).toHaveLength(1))
    expect(sent[0]).toMatchObject({
      kind: 'memory',
      period: 'bet 1960 and 1969',
      places: ['Riesen gebirge'],
      topics: ['family', 'travel', 'history'],
    })
  })

  it('hides the period for diary entries and shows the suggested kind', async () => {
    current = memory
    renderEntry(memory)
    fireEvent.click(await screen.findByRole('button', { name: 'Diary' }))
    expect(screen.queryByRole('textbox', { name: /When did it happen/ })).toBeNull()
    expect(screen.getByText(/Suggestion: Memory/)).toBeInTheDocument()
  })

  it('links the places of a confirmed entry to the journal', async () => {
    current = { ...memory, status: 'confirmed' }
    renderEntry(current)
    expect(await screen.findByRole('link', { name: 'Breslau' })).toHaveAttribute('href', '/journal?place=Breslau')
    fireEvent.click(screen.getByRole('button', { name: 'Children' }))
    expect(screen.queryByRole('link', { name: 'Breslau' })).toBeNull()
  })

  it('splits a group mention into known and new people', async () => {
    current = withKids
    renderEntry(withKids)
    // Only rows without a name are offered for splitting: “die Kinder” and “Papa”, not Hilde.
    const splits = await screen.findAllByRole('button', { name: 'Split into people' })
    expect(splits).toHaveLength(2)
    fireEvent.click(splits[0] as HTMLElement)
    const editor = screen.getByRole('region', { name: 'Who is “die Kinder”?' })
    expect(within(editor).getByText('Nobody chosen yet.')).toBeInTheDocument()
    const greta = await within(editor).findByRole('button', { name: 'Greta (Daughter)' })
    expect(within(editor).queryByRole('button', { name: /Father/ })).toBeNull()
    fireEvent.click(greta)
    expect(greta).toHaveAttribute('aria-pressed', 'true')
    fireEvent.change(within(editor).getByRole('textbox', { name: 'Name' }), { target: { value: ' Max ' } })
    fireEvent.change(within(editor).getByRole('combobox', { name: 'Relation' }), { target: { value: 'son' } })
    fireEvent.click(within(editor).getByRole('button', { name: 'Add' }))
    expect(within(editor).getByText('Max (Son)')).toBeInTheDocument()
    fireEvent.click(within(editor).getByRole('button', { name: 'Apply' }))

    expect(screen.queryByRole('region', { name: /Who is/ })).toBeNull()
    expect(screen.getAllByText('from “die Kinder”')).toHaveLength(2)
    expect(screen.getAllByRole('textbox', { name: 'Name' }).map((x) => (x as HTMLInputElement).value)).toEqual([
      'Greta',
      'Max',
      '',
      'Hilde',
    ])
    expect(screen.getAllByRole('button', { name: 'Undo split' })).toHaveLength(1)
    expect(screen.getAllByRole('button', { name: 'Split into people' })).toHaveLength(1)

    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(sent).toHaveLength(1))
    expect(sent[0]?.persons).toEqual([
      { mention: 'die Kinder', name: 'Greta', relation: 'daughter', group: 'die Kinder' },
      { mention: 'die Kinder', name: 'Max', relation: 'son', group: 'die Kinder' },
      { mention: 'Papa', name: '', relation: 'father' },
      { mention: 'Oma Hilde', name: 'Hilde', relation: 'grandmother' },
    ])
    expect(sent[0]?.groups).toEqual([
      {
        mention: 'die Kinder',
        members: [
          { name: 'Greta', relation: 'daughter' },
          { name: 'Max', relation: 'son' },
        ],
        source: 'split',
      },
    ])
    // Saved, the rows still show where they came from.
    await waitFor(() => expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled())
    expect(screen.getAllByText('from “die Kinder”')).toHaveLength(2)
  })

  it('undoes a split', async () => {
    current = withKids
    renderEntry(withKids)
    fireEvent.click((await screen.findAllByRole('button', { name: 'Split into people' }))[0] as HTMLElement)
    const editor = screen.getByRole('region', { name: 'Who is “die Kinder”?' })
    fireEvent.click(await within(editor).findByRole('button', { name: 'Greta (Daughter)' }))
    fireEvent.click(within(editor).getByRole('button', { name: 'Apply' }))
    expect(screen.getByRole('button', { name: 'Save' })).toBeEnabled()
    fireEvent.click(screen.getByRole('button', { name: 'Undo split' }))
    expect(screen.queryByText(/from “die Kinder”/)).toBeNull()
    expect(screen.getAllByRole('textbox', { name: 'Mention' }).map((x) => (x as HTMLInputElement).value)).toEqual([
      'die Kinder',
      'Papa',
      'Oma Hilde',
    ])
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled()
  })

  it('undoes a split the group memory made, back to the suggestion', async () => {
    current = {
      ...withKids,
      persons: [
        { mention: 'die Kinder', name: 'Greta', relation: 'daughter', group: 'die Kinder' },
        { mention: 'die Kinder', name: 'Max', relation: 'son', group: 'die Kinder' },
        { mention: 'Papa', name: '', relation: 'father' },
        { mention: 'Oma Hilde', name: 'Hilde', relation: 'grandmother' },
      ],
    }
    renderEntry(current)
    fireEvent.click(await screen.findByRole('button', { name: 'Undo split' }))
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(sent).toHaveLength(1))
    expect(sent[0]?.persons).toEqual(withKids.persons)
    expect(sent[0]?.groups).toEqual([])
  })
})

describe('EntryPage photos', () => {
  let current: Entry
  let searches: string[]
  let linked: string[][]
  beforeEach(() => {
    searches = []
    linked = []
    current = { ...memory, persons: [{ mention: 'Mutti', name: 'Gertrud', relation: 'mother' }] }
    vi.stubGlobal(
      'fetch',
      vi.fn(async (path: string, init?: RequestInit) => {
        let body: unknown = []
        if (path === '/api/me/immich') body = { configured: true, connected: true, name: 'oma' }
        else if (path.startsWith('/api/me/immich/search')) {
          searches.push(decodeURIComponent(path))
          body = [
            { id: 'a1', takenAt: '1940-06-01T10:00:00', type: 'IMAGE', fileName: 'schule.jpg' },
            { id: 'a2', takenAt: '1941-06-01T10:00:00', type: 'IMAGE', fileName: 'garten.jpg' },
          ]
        } else if (path === `/api/entries/${current.id}/photos`) {
          const { photos } = JSON.parse(String(init?.body)) as { photos: string[] }
          linked.push(photos)
          current = { ...current, photos }
          body = current
        } else if (path === `/api/entries/${current.id}`) body = current
        return new Response(JSON.stringify(body), { headers: { 'Content-Type': 'application/json' } })
      }),
    )
  })
  afterEach(() => vi.unstubAllGlobals())

  it('links photos from the time of a memory and from its people', async () => {
    renderEntry(current)
    fireEvent.click(await screen.findByRole('button', { name: 'Add photos' }))
    await screen.findByRole('button', { name: /Select schule.jpg/ })
    expect(searches[0]).toMatch(/from=(1937-12-31|1938-01-01)/)
    expect(searches[0]).toMatch(/to=(1942-12-31|1943-01-01)/)
    fireEvent.click(screen.getByRole('button', { name: 'With these people' }))
    await waitFor(() => expect(searches.some((s) => s.includes('persons=Gertrud'))).toBe(true))
    fireEvent.click(await screen.findByRole('button', { name: /Select garten.jpg/ }))
    fireEvent.click(screen.getByRole('button', { name: 'Link 1 photo' }))
    await waitFor(() => expect(linked).toEqual([['a2']]))
    expect(await screen.findByRole('button', { name: 'Show photo 1 large' })).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Remove photo 1' }))
    await waitFor(() => expect(linked).toEqual([['a2'], []]))
  })

  it('points to the account settings when no key is set', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async (path: string) => {
        const body =
          path === '/api/me/immich'
            ? { configured: true, connected: false }
            : path === `/api/entries/${current.id}`
              ? current
              : []
        return new Response(JSON.stringify(body), { headers: { 'Content-Type': 'application/json' } })
      }),
    )
    renderEntry(current)
    expect(await screen.findByText(/connect your account under ⚙ → Me/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Add photos' })).toBeNull()
  })
})
