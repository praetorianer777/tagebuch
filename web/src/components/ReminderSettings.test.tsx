import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen } from '@testing-library/react'
import type { ReactNode } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { ReminderState } from '../api/client'
import { I18nProvider } from '../i18n'
import * as push from '../lib/push'
import { ReminderSettings } from './ReminderSettings'

vi.mock('../lib/push', () => ({
  pushProblem: vi.fn(),
  currentSubscription: vi.fn(),
  requestPermission: vi.fn(),
  subscribe: vi.fn(),
  timeZone: () => 'Europe/Berlin',
}))

const endpoint = 'https://push.example.com/device'
const subscriptionJSON = { endpoint, keys: { p256dh: 'p', auth: 'a' } }
const subscription = {
  endpoint,
  toJSON: () => subscriptionJSON,
  unsubscribe: vi.fn(async () => true),
} as unknown as PushSubscription

function wrapper({ children }: { children: ReactNode }) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return (
    <I18nProvider>
      <QueryClientProvider client={qc}>{children}</QueryClientProvider>
    </I18nProvider>
  )
}

describe('ReminderSettings', () => {
  let server: ReminderState
  let requests: { method: string; path: string; body?: unknown }[]

  beforeEach(() => {
    localStorage.clear()
    server = { publicKey: 'BKey', reminder: null }
    requests = []
    vi.mocked(push.pushProblem).mockResolvedValue(null)
    vi.mocked(push.currentSubscription).mockResolvedValue(null)
    vi.mocked(push.requestPermission).mockResolvedValue('granted')
    vi.mocked(push.subscribe).mockResolvedValue(subscription)
    vi.stubGlobal(
      'fetch',
      vi.fn(async (path: string, init?: RequestInit) => {
        const method = init?.method ?? 'GET'
        const body = init?.body ? JSON.parse(String(init.body)) : undefined
        requests.push({ method, path, body })
        if (method === 'PUT') {
          server = { ...server, reminder: { time: body.time, secondTime: body.secondTime, timeZone: body.timeZone } }
          vi.mocked(push.currentSubscription).mockResolvedValue(subscription)
        }
        if (method === 'DELETE') server = { ...server, reminder: null }
        return new Response(JSON.stringify(server), { headers: { 'Content-Type': 'application/json' } })
      }),
    )
  })
  afterEach(() => {
    vi.unstubAllGlobals()
    vi.clearAllMocks()
  })

  it('turns the reminder on, changes the time and turns it off', async () => {
    render(<ReminderSettings />, { wrapper })
    const time = await screen.findByLabelText('Time')
    expect(time).toHaveValue('20:00')
    expect(screen.getByText(/added to the home screen \(iOS 16\.4 or newer\)/)).toBeInTheDocument()

    fireEvent.change(time, { target: { value: '21:15' } })
    fireEvent.click(screen.getByRole('button', { name: 'Turn on' }))
    expect(await screen.findByText('On: every day at 21:15 on this device.')).toBeInTheDocument()
    expect(push.requestPermission).toHaveBeenCalledOnce()
    expect(push.subscribe).toHaveBeenCalledWith('BKey')
    expect(requests.find((r) => r.method === 'PUT')?.body).toEqual({
      subscription: subscriptionJSON,
      time: '21:15',
      secondTime: '',
      timeZone: 'Europe/Berlin',
      title: 'Tagebuch',
      body: 'What happened today? Tap to record.',
      morningBody: 'Good morning! What is on your mind? Tap to record.',
      questionTitle: 'A question for you',
    })
    expect(requests.at(-1)?.path).toBe(`/api/me/reminder?endpoint=${encodeURIComponent(endpoint)}`)

    const change = screen.getByRole('button', { name: 'Change time' })
    expect(change).toBeDisabled()
    fireEvent.change(screen.getByLabelText('Time'), { target: { value: '07:00' } })
    fireEvent.click(change)
    expect(await screen.findByText('On: every day at 07:00 on this device.')).toBeInTheDocument()
    expect(push.requestPermission).toHaveBeenCalledOnce()

    fireEvent.click(screen.getByRole('button', { name: 'Turn off' }))
    expect(await screen.findByRole('button', { name: 'Turn on' })).toBeInTheDocument()
    expect(requests.some((r) => r.method === 'DELETE')).toBe(true)
    expect(subscription.unsubscribe).toHaveBeenCalled()
  })

  it('takes a second time and removes it again', async () => {
    render(<ReminderSettings />, { wrapper })
    fireEvent.click(await screen.findByRole('button', { name: 'Add a second time' }))
    expect(screen.getByLabelText('Second time')).toHaveValue('08:00')
    fireEvent.change(screen.getByLabelText('Second time'), { target: { value: '07:30' } })
    fireEvent.click(screen.getByRole('button', { name: 'Turn on' }))
    expect(await screen.findByText('On: every day at 07:30 and 20:00 on this device.')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Remove the second time' }))
    fireEvent.click(screen.getByRole('button', { name: 'Change time' }))
    expect(await screen.findByText('On: every day at 20:00 on this device.')).toBeInTheDocument()
  })

  it('stays off when notifications are not allowed', async () => {
    vi.mocked(push.requestPermission).mockResolvedValue('denied')
    render(<ReminderSettings />, { wrapper })
    fireEvent.click(await screen.findByRole('button', { name: 'Turn on' }))
    vi.mocked(push.pushProblem).mockResolvedValue('denied')
    expect(await screen.findByText(/Notifications for this app are blocked/)).toBeInTheDocument()
    expect(push.subscribe).not.toHaveBeenCalled()
    expect(requests.some((r) => r.method === 'PUT')).toBe(false)
  })

  it('explains when the browser cannot receive pushes', async () => {
    vi.mocked(push.pushProblem).mockResolvedValue('unsupported')
    render(<ReminderSettings />, { wrapper })
    expect(await screen.findByText(/cannot receive notifications/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Turn on' })).not.toBeInTheDocument()
    expect(requests).toEqual([])
  })
})
