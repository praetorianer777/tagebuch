import { act, fireEvent, render, screen } from '@testing-library/react'
import type { ReactNode } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { I18nProvider } from '../i18n'
import { installMode, isIos } from '../lib/install'
import { InstallBanner, InstallSection } from './Install'

const wrapper = ({ children }: { children: ReactNode }) => <I18nProvider>{children}</I18nProvider>

function offerInstall() {
  const event = Object.assign(new Event('beforeinstallprompt', { cancelable: true }), {
    prompt: vi.fn(async () => {}),
  })
  act(() => {
    window.dispatchEvent(event)
  })
  return event
}

describe('installMode', () => {
  it('hides everything in the installed app', () => {
    expect(installMode({ standalone: true, ios: true, canPrompt: true })).toBe('installed')
  })
  it('prefers the browser prompt', () => {
    expect(installMode({ standalone: false, ios: false, canPrompt: true })).toBe('prompt')
  })
  it('explains the share menu on iOS', () => {
    expect(installMode({ standalone: false, ios: true, canPrompt: false })).toBe('ios')
  })
  it('offers nothing where installing is impossible', () => {
    expect(installMode({ standalone: false, ios: false, canPrompt: false })).toBe('none')
  })
})

describe('isIos', () => {
  it('knows iPhones and iPads posing as Macs', () => {
    expect(isIos('Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X)', 5)).toBe(true)
    expect(isIos('Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)', 5)).toBe(true)
    expect(isIos('Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)', 0)).toBe(false)
    expect(isIos('Mozilla/5.0 (Linux; Android 15)', 5)).toBe(false)
  })
})

describe('InstallBanner', () => {
  beforeEach(() => {
    localStorage.clear()
    localStorage.setItem('tagebuch.language', 'en')
  })
  afterEach(() => {
    act(() => {
      window.dispatchEvent(new Event('appinstalled'))
    })
  })

  it('stays hidden until the browser offers installing', () => {
    render(<InstallBanner />, { wrapper })
    expect(screen.queryByRole('button', { name: 'Install app' })).toBeNull()
  })

  it('opens the browser prompt once', () => {
    render(<InstallBanner />, { wrapper })
    const event = offerInstall()
    expect(event.defaultPrevented).toBe(true)
    fireEvent.click(screen.getByRole('button', { name: 'Install app' }))
    expect(event.prompt).toHaveBeenCalledOnce()
    expect(screen.queryByRole('button', { name: 'Install app' })).toBeNull()
  })

  it('remembers that it was dismissed', () => {
    const { unmount } = render(<InstallBanner />, { wrapper })
    offerInstall()
    fireEvent.click(screen.getByRole('button', { name: 'Not now' }))
    expect(screen.queryByRole('button', { name: 'Install app' })).toBeNull()
    unmount()
    render(<InstallBanner />, { wrapper })
    expect(screen.queryByRole('button', { name: 'Install app' })).toBeNull()
    render(<InstallSection />, { wrapper })
    expect(screen.getByRole('button', { name: 'Install app' })).toBeInTheDocument()
  })
})
