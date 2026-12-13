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
  recordedAt: string
  createdAt: string
  updatedAt: string
  status: Status
  error: string
  audioMime: string
  durationSeconds: number
  transcript: string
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
}

export interface EntryInput {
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

export const api = {
  authState: (signal?: AbortSignal) => request<AuthState>('GET', '/api/auth/state', undefined, signal),
  login: (username: string, password: string) => request<AuthState>('POST', '/api/auth/login', { username, password }),
  logout: () => request<AuthState>('POST', '/api/auth/logout'),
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
  testService: (service: 'stt' | 'llm') => request<TestResult>('POST', `/api/settings/test/${service}`),
  modelStatus: (signal?: AbortSignal) => request<ModelStatus>('GET', '/api/settings/model', undefined, signal),
  pullModel,
  status: (signal?: AbortSignal) =>
    request<{ counts: Record<Status, number> }>('GET', '/api/status', undefined, signal),
  entries: (params: Record<string, string>, signal?: AbortSignal) =>
    request<Entry[]>('GET', `/api/entries?${new URLSearchParams(params)}`, undefined, signal),
  persons: (scope: Scope, signal?: AbortSignal) =>
    request<PersonCount[]>('GET', `/api/persons?scope=${scope}`, undefined, signal),
  entry: (id: number, signal?: AbortSignal) => request<Entry>('GET', `/api/entries/${id}`, undefined, signal),
  upload: (form: FormData) => request<Entry>('POST', '/api/entries', form),
  update: (id: number, input: EntryInput) => request<Entry>('PUT', `/api/entries/${id}`, input),
  confirm: (id: number) => request<Entry>('POST', `/api/entries/${id}/confirm`),
  process: (id: number) => request<Entry>('POST', `/api/entries/${id}/process`),
  retryFailed: () => request<{ requeued: number }>('POST', '/api/entries/retry-failed'),
  remove: (id: number) => request<{ deleted: boolean }>('DELETE', `/api/entries/${id}`),
  audioUrl: (id: number) => `/api/entries/${id}/audio`,
}
