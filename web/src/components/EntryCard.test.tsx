import { render, screen } from '@testing-library/react'
import type { ReactNode } from 'react'
import { MemoryRouter } from 'react-router'
import { beforeEach, describe, expect, it } from 'vitest'
import type { Entry } from '../api/client'
import { I18nProvider } from '../i18n'
import { EntryCard } from './EntryCard'

const base: Entry = {
  id: 7,
  userId: 1,
  author: 'Oma Hilde',
  shared: false,
  recordedAt: '2026-12-11T12:42:05Z',
  createdAt: '2026-12-11T12:42:10Z',
  updatedAt: '2026-12-11T12:43:00Z',
  status: 'review',
  error: '',
  audioMime: 'audio/webm',
  durationSeconds: 75,
  transcript: 'Heute war Gretas Einschulung.',
  title: 'Gretas Einschulung',
  text: 'Heute war Gretas Einschulung.',
  mood: 'positive',
  family: true,
  suggestedMood: 'positive',
  suggestedFamily: true,
  confirmedAt: null,
  persons: [],
}

function wrapper({ children }: { children: ReactNode }) {
  return (
    <I18nProvider>
      <MemoryRouter>{children}</MemoryRouter>
    </I18nProvider>
  )
}

describe('EntryCard', () => {
  beforeEach(() => localStorage.clear())

  it('links entries in review to their page', () => {
    render(<EntryCard entry={base} />, { wrapper })
    expect(screen.getByRole('link')).toHaveAttribute('href', '/entry/7')
    expect(screen.getByText('Positive')).toBeInTheDocument()
    expect(screen.getByText('Family')).toBeInTheDocument()
    expect(screen.getByText('1:15')).toBeInTheDocument()
  })

  it('does not link entries still being processed', () => {
    render(<EntryCard entry={{ ...base, status: 'queued', title: '', mood: '', text: '' }} />, {
      wrapper,
    })
    expect(screen.queryByRole('link')).toBeNull()
    expect(screen.getByText('Transcribing …')).toBeInTheDocument()
  })

  it('names the author in the family view', () => {
    render(<EntryCard entry={{ ...base, status: 'confirmed', shared: true }} showAuthor />, { wrapper })
    expect(screen.getByText(/Oma Hilde/)).toBeInTheDocument()
    expect(screen.queryByText('Shared')).toBeNull()
  })

  it('speaks German when chosen', () => {
    localStorage.setItem('tagebuch.language', 'de')
    render(<EntryCard entry={base} />, { wrapper })
    expect(screen.getByText('Positiv')).toBeInTheDocument()
    expect(document.documentElement.lang).toBe('de')
  })

  it('shows why processing failed', () => {
    render(<EntryCard entry={{ ...base, status: 'failed', error: 'no speech' }} />, {
      wrapper,
    })
    expect(screen.getByText(/no speech/)).toBeInTheDocument()
  })
})
