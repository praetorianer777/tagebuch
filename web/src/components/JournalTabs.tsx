import { Link } from 'react-router'
import type { Scope } from '../api/client'
import { useI18n } from '../i18n'

/** Switches between the entries of a journal and the people mentioned in them. */
export function JournalTabs({ scope, current }: { scope: Scope; current: 'entries' | 'people' | 'insights' }) {
  const { t } = useI18n()
  const tabs: { key: string; label: string; to: string }[] = [
    { key: 'entries', label: t.people.entries, to: scope === 'family' ? '/family' : '/journal' },
    { key: 'people', label: t.people.heading, to: scope === 'family' ? '/people?scope=family' : '/people' },
  ]
  if (scope === 'mine') tabs.push({ key: 'insights', label: t.insights.tab, to: '/insights' })
  return (
    <nav aria-label={t.people.tabs} className="flex gap-2 border-b border-line">
      {tabs.map((tab) => (
        <Link
          key={tab.key}
          to={tab.to}
          aria-current={current === tab.key ? 'page' : undefined}
          className={`-mb-px inline-flex min-h-12 items-center border-b-2 px-4 ${
            current === tab.key
              ? 'border-accent font-semibold text-accent'
              : 'border-transparent font-medium text-muted hover:text-ink'
          }`}
        >
          {tab.label}
        </Link>
      ))}
    </nav>
  )
}
