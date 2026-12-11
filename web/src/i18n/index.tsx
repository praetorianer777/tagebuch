import { createContext, type ReactNode, useCallback, useContext, useEffect, useMemo, useState } from 'react'
import { de } from './de'
import { en, type Messages } from './en'

export const languages = { en: 'English', de: 'Deutsch' } as const
export type Language = keyof typeof languages

const messages: Record<Language, Messages> = { en, de }
const storageKey = 'tagebuch.language'

function stored(): Language {
  const v = localStorage.getItem(storageKey)
  return v && v in messages ? (v as Language) : 'en'
}

interface I18n {
  t: Messages
  language: Language
  setLanguage: (l: Language) => void
}

const I18nContext = createContext<I18n | null>(null)

/** Interface language, English unless the user picked another on this device. */
export function I18nProvider({ children }: { children: ReactNode }) {
  const [language, setState] = useState<Language>(stored)
  const setLanguage = useCallback((l: Language) => {
    localStorage.setItem(storageKey, l)
    setState(l)
  }, [])
  useEffect(() => {
    document.documentElement.lang = language
  }, [language])
  const value = useMemo(() => ({ t: messages[language], language, setLanguage }), [language, setLanguage])
  return <I18nContext.Provider value={value}>{children}</I18nContext.Provider>
}

export function useI18n(): I18n {
  const ctx = useContext(I18nContext)
  if (!ctx) throw new Error('useI18n outside of I18nProvider')
  return ctx
}

export function LanguageSelect() {
  const { t, language, setLanguage } = useI18n()
  return (
    <label className="inline-flex min-h-11 items-center gap-3 font-medium">
      {t.common.language}
      <select
        value={language}
        onChange={(e) => setLanguage(e.target.value as Language)}
        className="min-h-11 rounded-lg border border-line-strong bg-surface px-3 text-base text-ink"
      >
        {Object.entries(languages).map(([code, name]) => (
          <option key={code} value={code} lang={code}>
            {name}
          </option>
        ))}
      </select>
    </label>
  )
}
