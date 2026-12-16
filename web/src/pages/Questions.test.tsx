import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Question, Questions as QuestionList } from '../api/client'
import { I18nProvider } from '../i18n'
import { Questions } from './Questions'

const theo = { id: 1, displayName: 'Theo' }
const oma = { id: 2, displayName: 'Oma Hilde' }
const greta = { id: 3, displayName: 'Greta' }

function question(
  id: number,
  from: typeof theo,
  to: typeof theo,
  text: string,
  more: Partial<Question> = {},
): Question {
  return {
    id,
    from,
    to,
    text,
    createdAt: '2026-12-14T09:00:00Z',
    declined: false,
    answered: false,
    answers: [],
    ...more,
  }
}

describe('Questions', () => {
  let calls: { method: string; url: string; body?: unknown }[]
  let list: QuestionList
  beforeEach(() => {
    localStorage.clear()
    localStorage.setItem('tagebuch.language', 'en')
    calls = []
    list = {
      received: [
        question(1, oma, theo, 'Wie war dein erster Schultag?'),
        question(2, greta, theo, 'Was war dein erstes Auto?', { answered: true, answers: [9] }),
      ],
      asked: [
        question(3, theo, oma, 'Wie habt ihr euch kennengelernt?', { answers: [7] }),
        question(4, theo, greta, 'Wo warst du im Sommer?'),
      ],
    }
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string, init?: RequestInit) => {
        const method = init?.method ?? 'GET'
        calls.push({ method, url, body: init?.body ? JSON.parse(String(init.body)) : undefined })
        const body =
          url === '/api/members'
            ? [greta, oma]
            : url === '/api/questions' && method === 'GET'
              ? list
              : url === '/api/questions'
                ? question(5, theo, oma, 'x')
                : {}
        return new Response(JSON.stringify(body), { status: method === 'POST' ? 201 : 200 })
      }),
    )
  })
  afterEach(() => vi.unstubAllGlobals())

  function renderPage() {
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    return render(
      <QueryClientProvider client={qc}>
        <I18nProvider>
          <MemoryRouter>
            <Questions />
          </MemoryRouter>
        </I18nProvider>
      </QueryClientProvider>,
    )
  }

  it('lists questions asked of you and by you', async () => {
    renderPage()
    expect(await screen.findByText('Oma Hilde asks')).toBeInTheDocument()
    const received = screen.getByRole('region', { name: 'Asked of you' })
    expect(within(received).getByRole('link', { name: 'Answer' })).toHaveAttribute('href', '/?question=1')
    expect(within(received).getByRole('link', { name: 'Read the answer' })).toHaveAttribute('href', '/entry/9')
    const asked = screen.getByRole('region', { name: 'Asked by you' })
    expect(within(asked).getByRole('link', { name: 'Read the answer' })).toHaveAttribute('href', '/entry/7')
    expect(within(asked).getByText('No shared answer yet')).toBeInTheDocument()
  })

  it('asks the chosen member', async () => {
    renderPage()
    await screen.findByRole('option', { name: 'Oma Hilde' })
    fireEvent.change(screen.getByLabelText('To'), { target: { value: '2' } })
    fireEvent.change(screen.getByLabelText('Your question'), { target: { value: 'Wie war der Krieg?' } })
    fireEvent.click(screen.getByRole('button', { name: 'Send question' }))
    expect(await screen.findByText('Sent. Oma Hilde sees it when opening the app.')).toBeInTheDocument()
    expect(calls).toContainEqual({ method: 'POST', url: '/api/questions', body: { to: 2, text: 'Wie war der Krieg?' } })
  })

  it('declines and withdraws', async () => {
    renderPage()
    fireEvent.click(await screen.findByRole('button', { name: 'Decline' }))
    fireEvent.click(screen.getAllByRole('button', { name: 'Withdraw' })[1] as HTMLElement)
    await waitFor(() => {
      expect(calls).toContainEqual({ method: 'PUT', url: '/api/questions/1/declined', body: { declined: true } })
      expect(calls).toContainEqual({ method: 'DELETE', url: '/api/questions/4', body: undefined })
    })
  })

  it('says when nobody else has an account', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(
        async (url: string) =>
          new Response(JSON.stringify(url === '/api/members' ? [] : { received: [], asked: [] }), { status: 200 }),
      ),
    )
    renderPage()
    expect(await screen.findByText('Nobody else has an account here yet.')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Send question' })).not.toBeInTheDocument()
  })
})
