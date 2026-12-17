import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import type { ReactNode } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Setting } from '../api/client'
import { I18nProvider } from '../i18n'
import { ServiceSettings } from './ServiceSettings'

const s = (name: string, extra: Partial<Setting> = {}): Setting => ({
  name,
  value: '',
  default: '',
  overridden: false,
  secret: false,
  set: false,
  defaultSet: false,
  ...extra,
})

const settings: Setting[] = [
  s('sttUrl', { value: 'http://stt:8000', default: 'http://stt:8000', set: true, defaultSet: true }),
  s('sttModel', { value: 'large', default: 'large', set: true, defaultSet: true }),
  s('sttLanguage'),
  s('sttKey', { secret: true }),
  s('llmApi', { value: 'ollama', default: 'ollama', set: true, defaultSet: true }),
  s('llmUrl', {
    value: 'http://llama:8080',
    default: 'http://ollama:11434',
    overridden: true,
    set: true,
    defaultSet: true,
  }),
  s('llmModel', { value: 'qwen', default: 'qwen', set: true, defaultSet: true }),
  s('llmKey', { secret: true, overridden: true, set: true }),
]

function wrapper({ children }: { children: ReactNode }) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return (
    <I18nProvider>
      <QueryClientProvider client={qc}>{children}</QueryClientProvider>
    </I18nProvider>
  )
}

const json = (v: unknown) => new Response(JSON.stringify(v), { headers: { 'Content-Type': 'application/json' } })

describe('ServiceSettings', () => {
  let sent: unknown
  let present: boolean
  let pullBody: ReadableStream<Uint8Array>
  let push: (line: object) => void
  let end: () => void
  beforeEach(() => {
    localStorage.clear()
    sent = undefined
    present = true
    pullBody = new ReadableStream({
      start(c) {
        const enc = new TextEncoder()
        push = (line) => c.enqueue(enc.encode(`${JSON.stringify(line)}\n`))
        end = () => c.close()
      },
    })
    vi.stubGlobal(
      'fetch',
      vi.fn(async (path: string, init?: RequestInit) => {
        if (path === '/api/settings/model') return json({ model: 'qwen', present, pulling: false })
        if (path === '/api/settings/pull') {
          return new Response(pullBody, { headers: { 'Content-Type': 'application/x-ndjson' } })
        }
        if (init?.method === 'PUT') sent = JSON.parse(String(init.body))
        return json(settings)
      }),
    )
  })
  afterEach(() => vi.unstubAllGlobals())

  it('shows each service collapsed with the address it uses', async () => {
    render(<ServiceSettings />, { wrapper })
    const stt = (await screen.findByText('Transcription (Whisper)')).closest('details')
    expect(stt).not.toHaveAttribute('open')
    expect(stt).toHaveTextContent('http://stt:8000')
    expect(screen.getByText('GoTree (family tree)').closest('details')).toHaveTextContent('not set up')
  })

  it('saves each service on its own: overrides, resets and new secrets', async () => {
    render(<ServiceSettings />, { wrapper })
    const urls = await screen.findAllByLabelText('Server address')
    expect(urls[0]).toHaveValue('')
    expect(urls[0]).toHaveAttribute('placeholder', 'http://stt:8000')
    expect(urls[1]).toHaveValue('http://llama:8080')

    fireEvent.change(urls[0] as HTMLElement, { target: { value: 'http://whisper:8771' } })
    fireEvent.change(urls[1] as HTMLElement, { target: { value: '' } })
    const keys = screen.getAllByLabelText('API key')
    fireEvent.change(keys[0] as HTMLElement, { target: { value: 'sk-new' } })
    fireEvent.click(screen.getByRole('button', { name: 'Remove key' }))
    const saves = screen.getAllByRole('button', { name: 'Save' })
    fireEvent.click(saves[0] as HTMLElement)
    await waitFor(() => expect(sent).toEqual({ sttUrl: 'http://whisper:8771', sttKey: 'sk-new' }))

    expect(screen.getAllByLabelText('Server address')[1]).toHaveValue('')
    fireEvent.click(saves[1] as HTMLElement)
    await waitFor(() => expect(sent).toEqual({ llmUrl: null, llmKey: null }))
  })

  it('shows a missing model and downloads it with progress', async () => {
    present = false
    render(<ServiceSettings />, { wrapper })
    expect(await screen.findByText('Model qwen is missing on the server.')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Download model' }))

    push({ status: 'pulling manifest' })
    expect(await screen.findByText('pulling manifest')).toBeInTheDocument()
    push({ status: 'pulling abc', total: 200, completed: 50 })
    expect(await screen.findByText('pulling abc – 25 %')).toBeInTheDocument()
    expect(screen.getByRole('progressbar', { name: 'Download progress' })).toHaveValue(25)
    expect(screen.getByRole('button', { name: 'Downloading …' })).toBeDisabled()

    present = true
    push({ status: 'success', done: true })
    end()
    expect(await screen.findByText('Model downloaded.')).toBeInTheDocument()
    expect(await screen.findByText('✓ Model qwen is on the server.')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Download model' })).not.toBeInTheDocument()
  })

  it('reports a failed download', async () => {
    present = false
    render(<ServiceSettings />, { wrapper })
    fireEvent.click(await screen.findByRole('button', { name: 'Download model' }))
    push({ status: 'pulling manifest' })
    push({ done: true, error: 'pull: file does not exist' })
    end()
    expect(await screen.findByRole('alert')).toHaveTextContent('Download failed: pull: file does not exist')
    expect(screen.getByRole('button', { name: 'Download model' })).toBeEnabled()
  })
})

describe('ServiceSettings for Immich', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('offers the own API key right below the address once it is saved', async () => {
    let url = ''
    vi.stubGlobal(
      'fetch',
      vi.fn(async (path: string, init?: RequestInit) => {
        if (path === '/api/me/immich') return json({ configured: url !== '', connected: false })
        if (init?.method === 'PUT') url = JSON.parse(String(init.body)).immichUrl ?? url
        return json([s('immichUrl', { value: url, overridden: url !== '', set: url !== '' })])
      }),
    )
    localStorage.setItem('tagebuch.language', 'en')
    render(<ServiceSettings />, { wrapper })
    fireEvent.click(await screen.findByText('Immich (photos)'))
    expect(await screen.findByText(/Save the Immich address first/)).toBeInTheDocument()
    expect(screen.queryByLabelText('API key')).not.toBeInTheDocument()

    const address = screen.getByLabelText('Address')
    fireEvent.change(address, { target: { value: 'http://immich:2283' } })
    fireEvent.submit(address.closest('form') as HTMLFormElement)
    expect(await screen.findByLabelText('API key')).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Your own API key' })).toBeInTheDocument()
  })
})
