import { ApiError, api } from '../api/client'

/**
 * Recordings are kept in IndexedDB until the server has them, so nothing
 * is lost when the phone has no connection or the server is down. Each
 * carries a client id; the server returns the existing entry when an
 * upload is repeated after a lost response. Each also carries the account
 * it was recorded under, so a recording made before someone else logs in
 * on the same phone does not end up in their diary.
 */
export interface PendingUpload {
  clientId: string
  userId: number
  blob: Blob
  recordedAt: string
  duration: number
  /** The question the recording answers, if the author picked one. */
  prompt?: string
  /** The family question it answers, if the prompt is one. */
  questionId?: number
}

const DB = 'tagebuch'
const STORE = 'uploads'
export const UPLOADS_CHANGED = 'tagebuch:uploads-changed'

function open(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const req = indexedDB.open(DB, 1)
    req.onupgradeneeded = () => req.result.createObjectStore(STORE, { keyPath: 'clientId' })
    req.onsuccess = () => resolve(req.result)
    req.onerror = () => reject(req.error)
  })
}

async function tx<T>(mode: IDBTransactionMode, fn: (s: IDBObjectStore) => IDBRequest<T>): Promise<T> {
  const db = await open()
  try {
    return await new Promise<T>((resolve, reject) => {
      const req = fn(db.transaction(STORE, mode).objectStore(STORE))
      req.onsuccess = () => resolve(req.result)
      req.onerror = () => reject(req.error)
    })
  } finally {
    db.close()
  }
}

export async function addPending(p: PendingUpload) {
  await tx('readwrite', (s) => s.put(p))
  window.dispatchEvent(new Event(UPLOADS_CHANGED))
}

export function listPending(): Promise<PendingUpload[]> {
  return tx('readonly', (s) => s.getAll() as IDBRequest<PendingUpload[]>)
}

async function removePending(clientId: string) {
  await tx('readwrite', (s) => s.delete(clientId))
  window.dispatchEvent(new Event(UPLOADS_CHANGED))
}

export function extensionFor(mime: string) {
  if (mime.includes('webm')) return 'webm'
  if (mime.includes('ogg')) return 'ogg'
  if (mime.includes('mp4') || mime.includes('m4a') || mime.includes('aac')) return 'm4a'
  if (mime.includes('mpeg') || mime.includes('mp3')) return 'mp3'
  if (mime.includes('wav')) return 'wav'
  return 'bin'
}

let flushing: Promise<FlushResult> | null = null

export interface FlushResult {
  uploaded: number
  left: number
  error?: unknown
}

/** Uploads every waiting recording, oldest first; only one run at a time. */
export function flushPending(userId: number): Promise<FlushResult> {
  flushing ??= doFlush(userId).finally(() => {
    flushing = null
  })
  return flushing
}

async function doFlush(userId: number): Promise<FlushResult> {
  const pending = (await listPending())
    .filter((p) => p.userId === userId)
    .sort((a, b) => a.recordedAt.localeCompare(b.recordedAt))
  let uploaded = 0
  for (const p of pending) {
    const form = new FormData()
    // Fields before the file: the server names the file after recordedAt.
    form.append('clientId', p.clientId)
    form.append('recordedAt', p.recordedAt)
    form.append('duration', String(p.duration))
    if (p.prompt) form.append('prompt', p.prompt)
    if (p.questionId) form.append('question', String(p.questionId))
    form.append('audio', p.blob, `aufnahme.${extensionFor(p.blob.type)}`)
    try {
      await api.upload(form)
    } catch (e) {
      // A rejected format will not get better by retrying; everything
      // else (offline, server down, logged out) is tried again later.
      if (e instanceof ApiError && (e.status === 415 || e.status === 413)) {
        await removePending(p.clientId)
        return {
          uploaded,
          left: pending.length - uploaded - 1,
          error: e,
        }
      }
      return {
        uploaded,
        left: pending.length - uploaded,
        error: e,
      }
    }
    await removePending(p.clientId)
    uploaded++
  }
  return { uploaded, left: 0 }
}
