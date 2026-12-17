import { Link } from 'react-router'
import type { Scope } from '../api/client'
import { useI18n } from '../i18n'

/** Switches between the entries of a journal and the people mentioned in them. */
export function JournalTabs({
  scope,
  current,
}: {
  scope: Scope
  current: 'entries' | 'people' | 'timeline' | 'questions' | 'insights'
}) {
  const { t } = useI18n()
  const tabs: { key: string; label: string; to: string }[] = [
    { key: 'entries', label: t.people.entries, to: scope === 'family' ? '/family' : '/journal' },
    { key: 'people', label: t.people.heading, to: scope === 'family' ? '/people?scope=family' : '/people' },
    { key: 'timeline', label: t.timeline.tab, to: scope === 'family' ? '/timeline?scope=family' : '/timeline' },
  ]
  if (scope === 'family') tabs.push({ key: 'questions', label: t.questions.tab, to: '/questions' })
  if (scope === 'mine') tabs.push({ key: 'insights', label: t.insights.tab, to: '/insights' })
  return (
    <nav
      aria-label={t.people.tabs}
      className="scrollbar-none -mx-4 flex gap-1 overflow-x-auto overflow-y-hidden border-b border-line px-4"
    >
      {tabs.map((tab) => (
        <Link
          key={tab.key}
          to={tab.to}
          aria-current={current === tab.key ? 'page' : undefined}
          className={`-mb-px inline-flex min-h-12 shrink-0 items-center border-b-2 px-3 ${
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
