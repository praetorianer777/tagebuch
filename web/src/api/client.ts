export type Mood = 'positive' | 'negative' | 'informative'
/** A diary entry is about the speaker's present, a memory recounts the past. */
export type Kind = 'diary' | 'memory'
export type Status = 'queued' | 'transcribed' | 'review' | 'confirmed' | 'failed'

export interface Person {
  mention: string
  name: string
  relation: string
  /** The mention of several people (“die Kinder”) this person was split from; absent for persons mentioned on their own. */
  group?: string
}

/** One of the people a group mention stands for; name may be empty when the relation says who it is. */
export interface GroupMember {
  name: string
  relation: string
}

/** A mention split into the people it stands for, sent with an entry update. */
export interface GroupSplit {
  mention: string
  members: GroupMember[]
  /** “split” when the user split the mention in this edit; left out, the server keeps the source it has. */
  source?: 'split' | 'memory'
}

/** What the account confirmed a group mention stands for: key is the lowercased mention. */
export interface PersonGroup {
  key: string
  members: GroupMember[]
  count: number
  updatedAt: string
}

/** Someone mentioned in entries, as listed on the people page. */
export interface PersonCount {
  name: string
  relation: string
  count: number
  latest: string
}

export type Scope = 'mine' | 'family'

/** What the account confirmed about someone: key is a lowercased mention or name. */
export interface KnownPerson {
  key: string
  name: string
  relation: string
  count: number
  updatedAt: string
}

/** A hint about the user's own entries; the app words it from kind and params. */
export interface Pattern {
  key: string
  kind: 'decade_gap' | 'person_mood' | 'topic_mood' | 'mood_change' | 'absent' | 'weekday_mood' | 'time_of_day'
  params: Record<string, string | number>
}

export interface Patterns {
  patterns: Pattern[]
  /** How many hints, or kinds of hints, were dismissed. */
  dismissed: number
}

/** Another account of the family. */
export interface Member {
  id: number
  displayName: string
  /** From the GoTree person the account picked as itself; missing when unknown. */
  birthYear?: number
}

/** How many diary entries were recorded in a year. */
export interface YearCount {
  year: number
  entries: number
}

/** One account asking another to tell about something. */
export interface Question {
  id: number
  from: Member
  to: Member
  text: string
  createdAt: string
  declined: boolean
  /** For the recipient: one of their entries answers it. */
  answered: boolean
  /** The answering entries the viewer may read; for the asker only shared, confirmed ones. */
  answers: number[]
}

export interface Questions {
  received: Question[]
  asked: Question[]
}

/** A story prompt the user answered, with when it was last answered. */
export interface AnsweredPrompt {
  prompt: string
  at: string
}

/** Whether Immich is set up, and whether this account's key works. */
export interface ImmichState {
  configured: boolean
  connected: boolean
  name?: string
  error?: string
}

export interface ImmichAsset {
  id: string
  /** Local time the photo was taken. */
  takenAt: string
  type: string
  fileName: string
}

export interface WeeklyReview {
  /** The Monday the week starts on, YYYY-MM-DD. */
  week: string
  status: 'pending' | 'done' | 'failed'
  text: string
  entries: number
  error: string
  updatedAt: string
}

export interface Reviews {
  reviews: WeeklyReview[]
  /** The Monday of the current week on the server. */
  thisWeek: string
}

export interface MoodCounts {
  positive: number
  negative: number
  informative: number
}

export interface MoodStats {
  days: (MoodCounts & { day: string })[]
  topics: (MoodCounts & { key: string })[]
  persons: (MoodCounts & { key: string })[]
}

export interface ChangeCount {
  from: string
  to: string
  count: number
}

/** Confirmed entries with a suggestion for the field (total), those corrected, and the most common changes. */
export interface FieldStats {
  total: number
  changed: number
  changes: ChangeCount[]
}

export interface TopicCount {
  topic: string
  count: number
}

/** How often the model was corrected, over all accounts; counts only, no content. */
export interface CorrectionStats {
  since: string
  mood: FieldStats
  family: FieldStats
  kind: FieldStats
  period: FieldStats & { modified: number; cleared: number; added: number }
  places: FieldStats & { entriesRemoved: number; entriesAdded: number; removed: number; added: number }
  topics: FieldStats & { removed: TopicCount[]; added: TopicCount[] }
  persons: FieldStats & {
    entriesAdded: number
    entriesRemoved: number
    relationChanged: number
    nameChanged: number
  }
}

export interface User {
  id: number
  username: string
  displayName: string
  isAdmin: boolean
  createdAt: string
  entries: number
}

export interface UserInput {
  username?: string
  displayName: string
  password: string
  isAdmin: boolean
}

export interface Setting {
  name: string
  value: string
  default: string
  overridden: boolean
  secret: boolean
  set: boolean
  defaultSet: boolean
}

export interface TestResult {
  ok: boolean
  detail: string
  seconds: number
  /** Set by tests that can say what happened in the app's language, e.g. gotree_read_only. */
  code?: string
  params?: ErrorParams
}

export interface ModelStatus {
  model: string
  present: boolean
  pulling: boolean
  error?: string
}

/** One line of the model download stream; the last one has done set. */
export interface PullLine {
  status?: string
  digest?: string
  total?: number
  completed?: number
  done?: boolean
  error?: string
}

export interface Reminder {
  time: string
  /** Another time of day, or empty. */
  secondTime: string
  timeZone: string
}

export interface ReminderState {
  publicKey: string
  reminder: Reminder | null
}

export interface ReminderInput extends Reminder {
  subscription: PushSubscriptionJSON
  title: string
  body: string
  morningBody: string
  questionTitle: string
}

export interface AuthState {
  loggedIn: boolean
  user?: User
  version?: string
}

export interface Entry {
  id: number
  userId: number
  author: string
  shared: boolean
  /** The day and time the entry is about; the author can move it. */
  recordedAt: string
  /** When it was recorded; never changes. */
  spokenAt: string
  createdAt: string
  updatedAt: string
  status: Status
  error: string
  audioMime: string
  durationSeconds: number
  transcript: string
  /** The question the author answered with this recording; empty otherwise. */
  prompt: string
  /** Set when the prompt is a question someone in the family asked; asker is their name. */
  questionId?: number | null
  asker?: string
  title: string
  text: string
  mood: Mood | ''
  family: boolean
  suggestedMood: Mood | ''
  suggestedFamily: boolean | null
  confirmedAt: string | null
  persons: Person[]
  kind: Kind
  /** GEDCOM date of the time a memory tells of, e.g. "ABT 1940"; empty for diary entries. */
  period: string
  places: string[]
  topics: string[]
  /** Empty, and the lists null, for entries classified before the model was asked for them. */
  suggestedKind: Kind | ''
  suggestedPeriod: string
  suggestedPlaces: string[] | null
  suggestedTopics: string[] | null
  /** The persons as proposed, before the person memory filled in relations; null for older entries. */
  suggestedPersons: Person[] | null
  /** Set once the owner sent the entry to GoTree; never sent for other people's entries. */
  gotree?: GoTreeState
  /** Ids of the Immich photos linked to the entry, in the author's library. */
  photos: string[]
  /** In search results: the text around the matched words, each between U+E000 and U+E001. */
  snippet?: string
}

/** The recording of an entry in GoTree: sent, pending (story sent, recording still to go), too_large or missing. */
export type GoTreeAudio = 'sent' | 'pending' | 'too_large' | 'missing'

export interface GoTreeState {
  storyId: number
  sentAt: string
  /** The entry was edited after it was sent. */
  changed: boolean
  audio: GoTreeAudio
}

/** Whether GoTree is set up, and who the account owner is there. */
export interface GoTreeMe {
  configured: boolean
  person: { id: number; name: string; birthYear?: number } | null
}

export interface GoTreePerson {
  id: number
  name: string
  sex: string
  birthDate: string
  deathDate: string
}

/** One person of an entry with the GoTree people it may be. */
export interface GoTreeMention {
  name: string
  relation: string
  /** Fit the relation. */
  candidates: GoTreePerson[]
  /** Found by name but do not fit the relation. */
  others: GoTreePerson[]
  /** Proposed person, 0 for none. */
  selected: number
  /** sent: as picked (or left out) when this entry was last sent; remembered: picked in another entry. */
  source: '' | 'sent' | 'remembered' | 'match'
}

export interface GoTreePreview {
  title: string
  date: string
  kind: string
  mood: string
  privacy: 'private' | 'family'
  author: GoTreePerson
  mentions: GoTreeMention[]
  sent: {
    storyId: number
    sentAt: string
    audio: GoTreeAudio
    changedHere: boolean
    changedThere: boolean
    goneThere: boolean
  } | null
}

export interface GoTreePick {
  name: string
  relation: string
  /** 0 leaves the person out. */
  personId: number
}

export interface GoTreeResult {
  entry: Entry
  storyId: number
  audio: GoTreeAudio
}

export interface EntryInput {
  /** RFC 3339; moves the entry to another day. Left out, the date stays. */
  recordedAt?: string
  title: string
  text: string
  mood: Mood | ''
  family: boolean
  shared: boolean
  persons: Person[]
  kind: Kind
  period: string
  places: string[]
  topics: string[]
  /** The splits shown in persons; confirming the entry teaches them. Left out, the server keeps those it has. */
  groups?: GroupSplit[]
}

export type ErrorParams = Record<string, string | number>

/** A failed request; message is the server's English text, code identifies the error for translation. */
export class ApiError extends Error {
  constructor(
    readonly status: number,
    message: string,
    readonly code = '',
    readonly params: ErrorParams = {},
  ) {
    super(message)
  }
}

interface ErrorBody {
  error?: string
  code?: string
  params?: ErrorParams
}

/** Fired when the server says the session is gone, so the app shows the login. */
export const UNAUTHORIZED_EVENT = 'tagebuch:unauthorized'

async function request<T>(method: string, path: string, body?: unknown, signal?: AbortSignal): Promise<T> {
  const init: RequestInit = { method, signal, credentials: 'same-origin' }
  if (body instanceof FormData) {
    init.body = body
  } else if (body !== undefined) {
    init.body = JSON.stringify(body)
    init.headers = { 'Content-Type': 'application/json' }
  }
  const res = await fetch(path, init)
  const data = await res.json().catch(() => ({}))
  if (!res.ok) {
    if (res.status === 401 && !path.startsWith('/api/auth/')) {
      window.dispatchEvent(new Event(UNAUTHORIZED_EVENT))
    }
    const body = data as ErrorBody
    throw new ApiError(res.status, body.error ?? res.statusText, body.code, body.params)
  }
  return data as T
}

/** Starts the model download and calls onLine for every progress line; rejects when the download fails. */
async function pullModel(onLine: (line: PullLine) => void): Promise<void> {
  const res = await fetch('/api/settings/pull', { method: 'POST', credentials: 'same-origin' })
  if (!res.ok || !res.body) {
    const data = await res.json().catch(() => ({}))
    if (res.status === 401) window.dispatchEvent(new Event(UNAUTHORIZED_EVENT))
    const body = data as ErrorBody
    throw new ApiError(res.status, body.error ?? res.statusText, body.code, body.params)
  }
  const reader = res.body.pipeThrough(new TextDecoderStream()).getReader()
  let buffer = ''
  for (;;) {
    const { value, done } = await reader.read()
    if (value) buffer += value
    const lines = buffer.split('\n')
    buffer = done ? '' : (lines.pop() ?? '')
    for (const text of lines) {
      if (!text.trim()) continue
      const line = JSON.parse(text) as PullLine
      if (line.done) {
        if (line.error) throw new Error(line.error)
        return
      }
      onLine(line)
    }
    if (done) throw new Error('connection lost')
  }
}

/** The most entries the server returns in one call. */
export const MAX_PAGE = 500

/** Every matching entry, fetched page by page, for views that count or sort all of them. */
async function allEntries(params: Record<string, string>, signal?: AbortSignal): Promise<Entry[]> {
  const all: Entry[] = []
  const seen = new Set<number>()
  for (let offset = 0; ; offset += MAX_PAGE) {
    const page = await api.entries({ ...params, limit: String(MAX_PAGE), offset: String(offset) }, signal)
    // An entry recorded meanwhile shifts the pages by one; skip the repeat.
    for (const e of page) {
      if (seen.has(e.id)) continue
      seen.add(e.id)
      all.push(e)
    }
    if (page.length < MAX_PAGE) return all
  }
}

export const api = {
  authState: (signal?: AbortSignal) => request<AuthState>('GET', '/api/auth/state', undefined, signal),
  login: (username: string, password: string) => request<AuthState>('POST', '/api/auth/login', { username, password }),
  logout: (signal?: AbortSignal) => request<AuthState>('POST', '/api/auth/logout', undefined, signal),
  changePassword: (current: string, next: string) =>
    request<{ changed: boolean }>('PUT', '/api/me/password', { current, new: next }),
  reminder: (endpoint: string | undefined, signal?: AbortSignal) =>
    request<ReminderState>(
      'GET',
      `/api/me/reminder${endpoint ? `?${new URLSearchParams({ endpoint })}` : ''}`,
      undefined,
      signal,
    ),
  saveReminder: (input: ReminderInput) => request<ReminderState>('PUT', '/api/me/reminder', input),
  deleteReminder: (endpoint: string) =>
    request<ReminderState>('DELETE', `/api/me/reminder?${new URLSearchParams({ endpoint })}`),
  reviews: (signal?: AbortSignal) => request<Reviews>('GET', '/api/me/reviews', undefined, signal),
  requestReview: (week: string) => request<WeeklyReview>('POST', `/api/me/reviews/${encodeURIComponent(week)}`),
  moods: (from: string, to: string, signal?: AbortSignal) =>
    request<MoodStats>(
      'GET',
      `/api/me/moods?${new URLSearchParams({ from, to, offset: String(-new Date().getTimezoneOffset()) })}`,
      undefined,
      signal,
    ),
  knownPeople: (signal?: AbortSignal) => request<KnownPerson[]>('GET', '/api/me/people', undefined, signal),
  forgetPerson: (key: string) => request<{ deleted: boolean }>('DELETE', `/api/me/people/${encodeURIComponent(key)}`),
  knownGroups: (signal?: AbortSignal) => request<PersonGroup[]>('GET', '/api/me/groups', undefined, signal),
  updateGroup: (key: string, members: GroupMember[]) =>
    request<PersonGroup>('PUT', `/api/me/groups/${encodeURIComponent(key)}`, { members }),
  forgetGroup: (key: string) => request<{ deleted: boolean }>('DELETE', `/api/me/groups/${encodeURIComponent(key)}`),
  correctionStats: (since: string, signal?: AbortSignal) =>
    request<CorrectionStats>(
      'GET',
      `/api/stats/corrections${since ? `?${new URLSearchParams({ since })}` : ''}`,
      undefined,
      signal,
    ),
  users: (signal?: AbortSignal) => request<User[]>('GET', '/api/users', undefined, signal),
  createUser: (input: UserInput) => request<User>('POST', '/api/users', input),
  updateUser: (id: number, input: UserInput) => request<User>('PUT', `/api/users/${id}`, input),
  deleteUser: (id: number) => request<{ deletedEntries: number }>('DELETE', `/api/users/${id}`),
  settings: (signal?: AbortSignal) => request<Setting[]>('GET', '/api/settings', undefined, signal),
  updateSettings: (changes: Record<string, string | null>) => request<Setting[]>('PUT', '/api/settings', changes),
  testService: (service: 'stt' | 'llm' | 'gotree' | 'immich') =>
    request<TestResult>('POST', `/api/settings/test/${service}`),
  modelStatus: (signal?: AbortSignal) => request<ModelStatus>('GET', '/api/settings/model', undefined, signal),
  pullModel,
  status: (signal?: AbortSignal) =>
    request<{ counts: Record<Status, number> }>('GET', '/api/status', undefined, signal),
  entries: (params: Record<string, string>, signal?: AbortSignal) =>
    request<Entry[]>('GET', `/api/entries?${new URLSearchParams(params)}`, undefined, signal),
  allEntries,
  correctPerson: (c: { name: string; relation: string; newName: string; newRelation: string }) =>
    request<{ changed: number }>('PUT', '/api/persons', c),
  persons: (scope: Scope, signal?: AbortSignal) =>
    request<PersonCount[]>('GET', `/api/persons?scope=${scope}`, undefined, signal),
  entry: (id: number, signal?: AbortSignal) => request<Entry>('GET', `/api/entries/${id}`, undefined, signal),
  upload: (form: FormData) => request<Entry>('POST', '/api/entries', form),
  update: (id: number, input: EntryInput) => request<Entry>('PUT', `/api/entries/${id}`, input),
  confirm: (id: number) => request<Entry>('POST', `/api/entries/${id}/confirm`),
  process: (id: number) => request<Entry>('POST', `/api/entries/${id}/process`),
  onThisDay: (date: Date, signal?: AbortSignal) =>
    request<Entry[]>(
      'GET',
      `/api/entries/on-this-day?${new URLSearchParams({
        day: `${String(date.getMonth() + 1).padStart(2, '0')}-${String(date.getDate()).padStart(2, '0')}`,
        year: String(date.getFullYear()),
        offset: String(-date.getTimezoneOffset()),
      })}`,
      undefined,
      signal,
    ),
  retryFailed: () => request<{ requeued: number }>('POST', '/api/entries/retry-failed'),
  remove: (id: number) => request<{ deleted: boolean }>('DELETE', `/api/entries/${id}`),
  audioUrl: (id: number) => `/api/entries/${id}/audio`,
  patterns: (signal?: AbortSignal) =>
    request<Patterns>('GET', `/api/me/patterns?offset=${-new Date().getTimezoneOffset()}`, undefined, signal),
  dismissPattern: (key: string) => request<{ dismissed: boolean }>('POST', '/api/me/patterns/dismissed', { key }),
  restorePatterns: () => request<{ restored: boolean }>('DELETE', '/api/me/patterns/dismissed'),
  members: (signal?: AbortSignal) => request<Member[]>('GET', '/api/members', undefined, signal),
  diaryYears: (signal?: AbortSignal) =>
    request<YearCount[]>('GET', `/api/me/years?offset=${-new Date().getTimezoneOffset()}`, undefined, signal),
  questions: (signal?: AbortSignal) => request<Questions>('GET', '/api/questions', undefined, signal),
  ask: (to: number, text: string) => request<Question>('POST', '/api/questions', { to, text }),
  withdraw: (id: number) => request<{ withdrawn: boolean }>('DELETE', `/api/questions/${id}`),
  decline: (id: number, declined: boolean) =>
    request<{ declined: boolean }>('PUT', `/api/questions/${id}/declined`, { declined }),
  answeredPrompts: (signal?: AbortSignal) => request<AnsweredPrompt[]>('GET', '/api/me/prompts', undefined, signal),
  immichMe: (signal?: AbortSignal) => request<ImmichState>('GET', '/api/me/immich', undefined, signal),
  setImmichKey: (key: string) => request<ImmichState>('PUT', '/api/me/immich', { key }),
  clearImmichKey: () => request<ImmichState>('DELETE', '/api/me/immich'),
  immichSearch: (params: Record<string, string>, signal?: AbortSignal) =>
    request<ImmichAsset[]>('GET', `/api/me/immich/search?${new URLSearchParams(params)}`, undefined, signal),
  immichThumbnailUrl: (asset: string) => `/api/me/immich/assets/${encodeURIComponent(asset)}/thumbnail`,
  setPhotos: (id: number, photos: string[]) => request<Entry>('PUT', `/api/entries/${id}/photos`, { photos }),
  noteInImmich: (id: number, note: string) =>
    request<{ changed: number; photos: number }>('POST', `/api/entries/${id}/photos/note`, { note }),
  photoUrl: (id: number, asset: string, size: 'thumbnail' | 'preview' = 'thumbnail') =>
    `/api/entries/${id}/photos/${encodeURIComponent(asset)}${size === 'preview' ? '?size=preview' : ''}`,
  gotreeMe: (signal?: AbortSignal) => request<GoTreeMe>('GET', '/api/me/gotree', undefined, signal),
  gotreeSearch: (q: string, signal?: AbortSignal) =>
    request<GoTreePerson[]>('GET', `/api/me/gotree/persons?${new URLSearchParams({ q })}`, undefined, signal),
  setGotreePerson: (personId: number) => request<GoTreeMe>('PUT', '/api/me/gotree', { personId }),
  clearGotreePerson: () => request<GoTreeMe>('DELETE', '/api/me/gotree'),
  gotreePreview: (id: number, signal?: AbortSignal) =>
    request<GoTreePreview>('GET', `/api/entries/${id}/gotree`, undefined, signal),
  sendToGotree: (id: number, persons: GoTreePick[], overwrite: boolean) =>
    request<GoTreeResult>('POST', `/api/entries/${id}/gotree`, { persons, overwrite }),
}
