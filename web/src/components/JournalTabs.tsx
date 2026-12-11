import { Link } from 'react-router'
import type { Scope } from '../api/client'
import { useI18n } from '../i18n'

/** Switches between the entries of a journal and the people mentioned in them. */
export function JournalTabs({ scope, current }: { scope: Scope; current: 'entries' | 'people' }) {
  const { t } = useI18n()
  const tabs = [
    { key: 'entries', label: t.people.entries, to: scope === 'family' ? '/family' : '/journal' },
    { key: 'people', label: t.people.heading, to: scope === 'family' ? '/people?scope=family' : '/people' },
  ] as const
  return (
    <nav aria-label={t.people.tabs} className="flex gap-1 border-b border-stone-200 text-sm dark:border-stone-800">
      {tabs.map((tab) => (
        <Link
          key={tab.key}
          to={tab.to}
          aria-current={current === tab.key ? 'page' : undefined}
          className={`-mb-px border-b-2 px-3 py-2 ${
            current === tab.key
              ? 'border-stone-900 font-semibold dark:border-white'
              : 'border-transparent text-stone-500 hover:text-stone-900 dark:hover:text-white'
          }`}
        >
          {tab.label}
        </Link>
      ))}
    </nav>
  )
}
