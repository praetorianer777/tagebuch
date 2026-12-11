import { render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { describe, expect, it } from 'vitest'
import type { Entry } from '../api/client'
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

describe('EntryCard', () => {
  it('links entries in review to their page', () => {
    render(<EntryCard entry={base} />, { wrapper: MemoryRouter })
    expect(screen.getByRole('link')).toHaveAttribute('href', '/eintrag/7')
    expect(screen.getByText('Positiv')).toBeInTheDocument()
    expect(screen.getByText('Familie')).toBeInTheDocument()
    expect(screen.getByText('1:15')).toBeInTheDocument()
  })

  it('does not link entries still being processed', () => {
    render(<EntryCard entry={{ ...base, status: 'queued', title: '', mood: '', text: '' }} />, {
      wrapper: MemoryRouter,
    })
    expect(screen.queryByRole('link')).toBeNull()
    expect(screen.getByText('Wird abgeschrieben …')).toBeInTheDocument()
  })

  it('names the author in the family view', () => {
    render(<EntryCard entry={{ ...base, status: 'confirmed', shared: true }} showAuthor />, { wrapper: MemoryRouter })
    expect(screen.getByText(/Oma Hilde/)).toBeInTheDocument()
    expect(screen.queryByText('Geteilt')).toBeNull()
  })

  it('shows why processing failed', () => {
    render(<EntryCard entry={{ ...base, status: 'failed', error: 'keine Sprache erkannt' }} />, {
      wrapper: MemoryRouter,
    })
    expect(screen.getByText(/keine Sprache erkannt/)).toBeInTheDocument()
  })
})
