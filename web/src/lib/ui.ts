/** Shared class lists, so that controls look alike and keep 44 px touch targets. */

const fieldBox =
  'block w-full rounded-lg border border-line-strong bg-surface px-3 py-2 text-base text-ink placeholder:text-muted'

export const field = `${fieldBox} min-h-11`

export const textArea = `${fieldBox} min-h-48 leading-relaxed`

export const shortTextArea = `${fieldBox} min-h-24 leading-relaxed`

export const primary =
  'inline-flex min-h-11 items-center justify-center gap-2 rounded-xl bg-accent px-5 py-2 font-semibold text-on-accent hover:bg-accent-strong disabled:opacity-40 disabled:hover:bg-accent'

export const secondary =
  'inline-flex min-h-11 items-center justify-center gap-2 rounded-xl border border-line-strong bg-surface px-5 py-2 font-medium text-ink hover:bg-surface-2 disabled:opacity-40'

/** A button or link that looks like a text link; its padding makes a 44 px target, so callers pull it back with -ml-2 or -mx-2 where it must line up with text. */
export const textButton =
  'inline-flex min-h-11 min-w-11 items-center justify-center gap-1.5 rounded-lg px-2 font-medium underline decoration-1 underline-offset-4 hover:bg-surface-2 disabled:opacity-40'

export const card = 'rounded-2xl border border-line bg-surface shadow-sm shadow-slate-900/5'

export const hint = 'text-sm text-muted'

export const sectionLabel = 'text-sm font-semibold tracking-wide text-muted uppercase'

/** Two columns from lg on, one below the other on a phone. */
export const twoColumns = 'space-y-6 lg:grid lg:grid-cols-2 lg:items-start lg:gap-10 lg:space-y-0'

/** From lg on: a sticky column on the left (filters, a summary) next to the content. */
export const sidebarGrid = 'lg:grid lg:grid-cols-[18rem_minmax(0,1fr)] lg:items-start lg:gap-10'

export const pageTitle = 'font-display text-[1.75rem] leading-tight font-semibold'

export const checkRow = 'flex min-h-11 cursor-pointer items-center gap-3 py-2'

export const chip = (active: boolean) =>
  `inline-flex min-h-11 items-center gap-2 rounded-full border px-4 text-sm font-medium ${
    active ? 'border-accent bg-accent text-on-accent' : 'border-line-strong bg-surface text-ink hover:bg-surface-2'
  }`
