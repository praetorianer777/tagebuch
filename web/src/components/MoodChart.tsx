import { useState } from 'react'
import type { MoodCounts } from '../api/client'
import { useI18n } from '../i18n'

/** Top to bottom in a stacked bar, left to right in a row: good above, bad at the baseline. */
const order = ['positive', 'informative', 'negative'] as const

const fill: Record<(typeof order)[number], string> = {
  positive: 'bg-mood-positive',
  informative: 'bg-mood-informative',
  negative: 'bg-mood-negative',
}

const total = (c: MoodCounts) => c.positive + c.informative + c.negative

export interface Bucket extends MoodCounts {
  /** Short label under the bar, empty to leave it out. */
  label: string
  /** The whole period, for the tooltip and the table. */
  title: string
}

export function MoodLegend() {
  const { t } = useI18n()
  return (
    <ul className="flex flex-wrap gap-x-4 gap-y-1 text-sm text-muted">
      {order.map((m) => (
        <li key={m} className="flex items-center gap-1.5">
          <span aria-hidden="true" className={`h-3 w-3 rounded-sm ${fill[m]}`} />
          {t.moods[m]}
        </li>
      ))}
    </ul>
  )
}

function Breakdown({ counts }: { counts: MoodCounts }) {
  const { t } = useI18n()
  return (
    <>
      {order
        .filter((m) => counts[m] > 0)
        .map((m) => t.insights.count(counts[m], t.moods[m]))
        .join(' · ')}
    </>
  )
}

/** Stacked bars of the moods per period, with a tooltip on hover or focus and a table view. */
export function MoodChart({ buckets }: { buckets: Bucket[] }) {
  const { t } = useI18n()
  const [active, setActive] = useState<number>()
  const max = Math.max(1, ...buckets.map(total))
  const shown = active === undefined ? undefined : buckets[active]
  return (
    <figure className="space-y-3">
      <MoodLegend />
      <div className="relative">
        {/* biome-ignore lint/a11y/noStaticElementInteractions: the table below gives the same numbers without a pointer */}
        <div
          className="flex h-44 items-end gap-1 border-b border-line-strong"
          onMouseLeave={() => setActive(undefined)}
        >
          {buckets.map((b, i) => (
            // biome-ignore lint/a11y/noStaticElementInteractions: the table below gives the same numbers without a pointer
            <div
              key={b.title}
              className={`flex h-full min-w-0 flex-1 flex-col justify-end rounded-t ${active === i ? 'bg-surface-2' : ''}`}
              onMouseEnter={() => setActive(i)}
            >
              <div
                className="mx-auto flex w-full max-w-8 flex-col gap-0.5"
                style={{ height: `${(total(b) / max) * 100}%` }}
              >
                {order
                  .filter((m) => b[m] > 0)
                  .map((m, j) => (
                    <div
                      key={m}
                      className={`${fill[m]} ${j === 0 ? 'rounded-t' : ''}`}
                      style={{ flexGrow: b[m], flexBasis: 0 }}
                    />
                  ))}
              </div>
            </div>
          ))}
        </div>
        {shown && (
          <div
            role="status"
            className="pointer-events-none absolute top-0 z-10 rounded-lg border border-line bg-surface px-3 py-2 text-sm shadow-md"
            style={{
              left: `${((active ?? 0) + 0.5) * (100 / buckets.length)}%`,
              transform: `translateX(${(active ?? 0) < buckets.length / 2 ? '12px' : 'calc(-100% - 12px)'})`,
            }}
          >
            <p className="font-semibold whitespace-nowrap text-ink">{shown.title}</p>
            <p className="whitespace-nowrap text-muted">
              {total(shown) === 0 ? t.insights.entries(0) : <Breakdown counts={shown} />}
            </p>
          </div>
        )}
        <div aria-hidden="true" className="mt-1 flex gap-1 text-xs text-muted">
          {buckets.map((b) => (
            <span key={b.title} className="min-w-0 flex-1 overflow-visible text-center whitespace-nowrap">
              {b.label}
            </span>
          ))}
        </div>
      </div>
      <TableView head={t.insights.period} rows={buckets.map((b) => ({ ...b, key: b.title }))} />
    </figure>
  )
}

/** One row per topic or person: how many entries, split by mood; hovering a row names the split. */
export function MoodRows({ rows, label }: { rows: (MoodCounts & { key: string; name: string })[]; label: string }) {
  const sorted = [...rows].sort((a, b) => total(b) - total(a) || a.name.localeCompare(b.name))
  const max = Math.max(1, ...sorted.map(total))
  return (
    <figure className="space-y-3">
      <MoodLegend />
      <ul aria-label={label} className="space-y-1">
        {sorted.map((r) => (
          <li
            key={r.key}
            className="group grid grid-cols-[7rem_1fr] items-center gap-3 rounded-lg py-1 hover:bg-surface-2"
          >
            <span className="truncate text-sm font-medium" title={r.name}>
              {r.name}
            </span>
            <span className="flex min-w-0 items-center gap-2">
              <span className="flex h-4 gap-0.5" style={{ width: `${(total(r) / max) * 70}%` }}>
                {order
                  .filter((m) => r[m] > 0)
                  .map((m, j, all) => (
                    <span
                      key={m}
                      className={`${fill[m]} ${j === all.length - 1 ? 'rounded-r' : ''}`}
                      style={{ flexGrow: r[m], flexBasis: 0 }}
                    />
                  ))}
              </span>
              <span className="text-sm whitespace-nowrap text-muted tabular-nums">
                <span className="group-hover:hidden">{total(r)}</span>
                <span className="hidden group-hover:inline">
                  <Breakdown counts={r} />
                </span>
              </span>
            </span>
          </li>
        ))}
      </ul>
      <TableView head={label} rows={sorted.map((r) => ({ ...r, title: r.name }))} />
    </figure>
  )
}

function TableView({ head, rows }: { head: string; rows: (MoodCounts & { key: string; title: string })[] }) {
  const { t } = useI18n()
  return (
    <details className="text-sm">
      <summary className="inline-flex min-h-11 cursor-pointer items-center font-medium text-accent">
        {t.insights.asTable}
      </summary>
      <table className="mt-2 w-full text-left tabular-nums">
        <thead className="text-muted">
          <tr>
            <th className="py-1 pr-3 font-medium">{head}</th>
            {order.map((m) => (
              <th key={m} className="py-1 pr-3 text-right font-medium">
                {t.moods[m]}
              </th>
            ))}
            <th className="py-1 text-right font-medium">{t.insights.total}</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => (
            <tr key={r.key} className="border-t border-line">
              <td className="py-1 pr-3">{r.title}</td>
              {order.map((m) => (
                <td key={m} className="py-1 pr-3 text-right">
                  {r[m]}
                </td>
              ))}
              <td className="py-1 text-right">{total(r)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </details>
  )
}
