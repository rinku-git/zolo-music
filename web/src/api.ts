import { useSyncExternalStore } from 'react'

export type Role = 'admin' | 'listener'

export interface User {
  id: string
  username: string
  role: Role
  disabled: boolean
  totp_enabled: boolean
  created_at: string
}

export interface AuthSession {
  accessToken: string
  refreshToken: string
  accessExpiresAt: string
  refreshExpiresAt: string
  user: User
}

interface TokenResponse {
  access_token: string
  refresh_token: string
  token_type: string
  expires_at: string
  refresh_expires_at: string
  user: User
}

export interface Stats {
  artists: number
  artists_missing_image: number
  releases: number
  recordings: number
  genres: number
  track_files: number
  storage_bytes: number
  review_open: number
  candidates_pending: number
}

export interface ReconcileSummary {
  search_vectors: number
  release_types: number
  review_items: number
  candidates: number
  duration_ms: number
  finished_at: string
}

export interface ReviewFile {
  sha256: string
  storage_key: string
  art_key?: string
  size_bytes: number
  duration_ms?: number
}

export interface ReviewTrack {
  release_id: string
  release_title: string
  release_track_id: string
  recording_id: string
  recording_title: string
  disc_no?: number
  track_no?: number
  artists?: string[]
}

export interface ReviewItem {
  id: number
  file: ReviewFile
  field: string
  reason: string
  source: string
  details?: unknown
  raw_tags?: unknown
  track?: ReviewTrack
  created_at: string
  resolved_at?: string
}

export interface ReviewPage {
  items: ReviewItem[]
  next_after?: number
  open_total: number
}

export interface Candidate {
  id: number
  release_track_id: string
  release_id: string
  release_title: string
  disc_no?: number
  track_no?: number
  base_recording_id: string
  base_title: string
  base_duration_ms?: number
  candidate_recording_id: string
  candidate_title: string
  candidate_duration_ms?: number
  artists?: string[]
  score: number
  duration_delta_ms?: number
  status: string
  created_at: string
  resolved_at?: string
}

export interface CandidatePage {
  candidates: Candidate[]
  next_after?: number
}

export interface Artist {
  id: string
  name: string
  sort_name?: string
  release_count: number
  has_art: boolean
  image_sha256?: string
}

export interface Release {
  id: string
  title: string
  type: string
  year?: number
  album_artist?: { id: string; name: string }
  track_count: number
  has_art: boolean
}

export interface ArtistDetail extends Artist {
  releases: Release[]
}

export interface SessionInfo {
  id: string
  user_id: string
  device_name?: string
  platform?: string
  created_at: string
  last_seen: string
  expires_at: string
  revoked_at?: string
}

export interface CreatedUser {
  user: User
  temporary_password?: string
  totp_secret?: string
  totp_url?: string
}

export interface BulkEditRequest {
  filter: { ids?: string[]; release_id?: string; artist_id?: string; genre_id?: string }
  set: { composer?: string; genre_id?: string }
}

export interface PresignResponse {
  mode: 'single' | 'multipart'
  key: string
  url?: string
  upload_id?: string
  expires_in: number
}

export interface UploadResult {
  track: {
    release_id: string
    release_track_id: string
    recording_id: string
    track_file_id: string
    existing: boolean
  }
  tags: {
    title: string
    artist: string
    album: string
    album_artist: string
    track: string
    disc: string
    date: string
    genre: string
  }
}

export class ApiError extends Error {
  readonly status: number
  readonly code?: string

  constructor(message: string, status: number, code?: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
  }
}

const STORAGE_KEY = 'musicapp.admin.session'
const API_BASE = (import.meta.env.VITE_API_BASE ?? '').replace(/\/+$/, '')

let current: AuthSession | null = readStored()
const listeners = new Set<() => void>()
let refreshing: Promise<boolean> | null = null

function readStored(): AuthSession | null {
  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    if (!raw) return null
    const parsed = JSON.parse(raw) as AuthSession
    if (!parsed.accessToken || !parsed.refreshToken || !parsed.user) return null
    return parsed
  } catch {
    return null
  }
}

function emit() {
  for (const listener of listeners) listener()
}

function subscribe(listener: () => void) {
  listeners.add(listener)
  return () => {
    listeners.delete(listener)
  }
}

export function getSession(): AuthSession | null {
  return current
}

export function useSession(): AuthSession | null {
  return useSyncExternalStore(subscribe, getSession, () => null)
}

function store(session: AuthSession | null) {
  current = session
  if (session) localStorage.setItem(STORAGE_KEY, JSON.stringify(session))
  else localStorage.removeItem(STORAGE_KEY)
  emit()
}

function toSession(tokens: TokenResponse): AuthSession {
  return {
    accessToken: tokens.access_token,
    refreshToken: tokens.refresh_token,
    accessExpiresAt: tokens.expires_at,
    refreshExpiresAt: tokens.refresh_expires_at,
    user: tokens.user,
  }
}

async function problem(res: Response): Promise<ApiError> {
  let detail = res.statusText || `HTTP ${res.status}`
  let code: string | undefined
  try {
    const body = (await res.json()) as { detail?: string; title?: string; code?: string }
    if (body && typeof body === 'object') {
      detail = body.detail ?? body.title ?? detail
      code = body.code
    }
  } catch {
    // respuesta sin JSON: se conserva el texto del status
  }
  return new ApiError(detail, res.status, code)
}

async function refresh(): Promise<boolean> {
  if (!current) return false
  if (!refreshing) {
    refreshing = (async () => {
      const token = current?.refreshToken
      if (!token) return false
      const res = await fetch(`${API_BASE}/v1/auth/refresh`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          refresh_token: token,
          device_name: 'panel admin',
          platform: 'web',
        }),
      })
      if (!res.ok) {
        store(null)
        return false
      }
      store(toSession((await res.json()) as TokenResponse))
      return true
    })().finally(() => {
      refreshing = null
    })
  }
  return refreshing
}

async function request<T>(path: string, init: RequestInit = {}, retry = true): Promise<T> {
  const headers = new Headers(init.headers)
  if (init.body != null && !(init.body instanceof FormData) && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json')
  }
  if (current) headers.set('Authorization', `Bearer ${current.accessToken}`)

  const res = await fetch(`${API_BASE}${path}`, { ...init, headers })
  if (res.status === 401 && retry && current) {
    if (await refresh()) return request<T>(path, init, false)
  }
  if (!res.ok) throw await problem(res)
  if (res.status === 204) return undefined as T
  const text = await res.text()
  return (text ? JSON.parse(text) : undefined) as T
}

// requestBlob descarga una imagen autenticada. El panel la muestra con una
// URL temporal porque <img> no puede enviar el Bearer del token.
async function requestBlob(path: string, retry = true): Promise<Blob> {
  const headers = new Headers()
  if (current) headers.set('Authorization', `Bearer ${current.accessToken}`)

  const res = await fetch(`${API_BASE}${path}`, { headers })
  if (res.status === 401 && retry && current) {
    if (await refresh()) return requestBlob(path, false)
  }
  if (!res.ok) throw await problem(res)
  return res.blob()
}

export async function login(input: {
  username: string
  password: string
  totp_code: string
}): Promise<AuthSession> {
  const res = await fetch(`${API_BASE}/v1/auth/login`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ ...input, device_name: 'panel admin', platform: 'web' }),
  })
  if (!res.ok) throw await problem(res)
  const session = toSession((await res.json()) as TokenResponse)
  store(session)
  return session
}

export async function logout(): Promise<void> {
  try {
    await request<void>('/v1/auth/logout', { method: 'POST' }, false)
  } catch {
    // aunque falle, la sesión local se descarta
  }
  store(null)
}

function query(params: Record<string, string | number | undefined>): string {
  const search = new URLSearchParams()
  for (const [key, value] of Object.entries(params)) {
    if (value !== undefined && value !== '') search.set(key, String(value))
  }
  const encoded = search.toString()
  return encoded ? `?${encoded}` : ''
}

export const api = {
  stats: () => request<Stats>('/v1/admin/stats'),
  reconcile: () => request<ReconcileSummary>('/v1/admin/reconcile', { method: 'POST' }),

  reviewQueue: (params: { status?: string; after?: number; limit?: number }) =>
    request<ReviewPage>(`/v1/admin/review-queue${query(params)}`),
  resolveReview: (id: number) =>
    request<void>(`/v1/admin/review-queue/${id}/resolve`, { method: 'POST' }),

  candidates: (params: { status?: string; after?: number; limit?: number }) =>
    request<CandidatePage>(`/v1/admin/recording-candidates${query(params)}`),
  resolveCandidate: (id: number, accept: boolean) =>
    request<void>(`/v1/admin/recording-candidates/${id}/resolve`, {
      method: 'POST',
      body: JSON.stringify({ accept }),
    }),

  bulkEditRecordings: (body: BulkEditRequest) =>
    request<{ updated: number }>('/v1/admin/recordings/bulk-edit', {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  recordingOverride: (id: string, field: string, value: string) =>
    request<{ field: string; value: string }>(`/v1/admin/recordings/${id}/overrides`, {
      method: 'POST',
      body: JSON.stringify({ field, value }),
    }),
  releaseOverride: (id: string, field: string, value: string) =>
    request<{ field: string; value: string }>(`/v1/admin/releases/${id}/overrides`, {
      method: 'POST',
      body: JSON.stringify({ field, value }),
    }),

  users: () => request<{ users: User[] }>('/v1/admin/users'),  createUser: (body: { username: string; password?: string; role: Role }) =>
    request<CreatedUser>('/v1/admin/users', { method: 'POST', body: JSON.stringify(body) }),
  updateUser: (
    id: string,
    body: { role?: Role; disabled?: boolean; reset_password?: boolean },
  ) => request<CreatedUser>(`/v1/admin/users/${id}`, { method: 'PATCH', body: JSON.stringify(body) }),
  resetUserTOTP: (id: string) =>
    request<CreatedUser>(`/v1/admin/users/${id}/totp/reset`, { method: 'POST' }),

  sessions: (userId?: string) =>
    request<{ sessions: SessionInfo[] }>(`/v1/admin/sessions${query({ user_id: userId })}`),
  revokeSession: (id: string) =>
    request<void>(`/v1/admin/sessions/${id}`, { method: 'DELETE' }),

  checkHashes: (hashes: string[]) =>
    request<{ existing: string[]; missing: string[] }>('/v1/ingest/check', {
      method: 'POST',
      body: JSON.stringify({ hashes }),
    }),
  presignAudio: (sha256: string, size: number) =>
    request<PresignResponse>('/v1/ingest/presign', {
      method: 'POST',
      body: JSON.stringify({ sha256, size, parts: 1 }),
    }),
  completeUpload: (body: { sha256: string; size: number; name: string }) =>
    request<UploadResult>('/v1/admin/uploads/complete', {
      method: 'POST',
      body: JSON.stringify(body),
    }),

  artists: (params: {
    after?: string
    limit?: number
    q?: string
    missing_image?: number
    with_releases?: number
  }) => request<{ artists: Artist[]; next_after?: string }>(`/v1/artists${query(params)}`),
  artist: (id: string) => request<ArtistDetail>(`/v1/artists/${id}`),
  artistArtBlob: (id: string, sha: string, variant: 'thumb' | 'full' = 'thumb') =>
    requestBlob(`/v1/artists/${id}/art?variant=${variant}&v=${sha}`),
  uploadArtistArt: (id: string, file: File) => {
    const body = new FormData()
    body.append('art', file)
    return request<{ artist_id: string; sha256: string }>(`/v1/admin/artists/${id}/art`, {
      method: 'POST',
      body,
    })
  },
  deleteArtistArt: (id: string) =>
    request<void>(`/v1/admin/artists/${id}/art`, { method: 'DELETE' }),
  releases: (params: { after?: string; limit?: number; type?: string; artist_id?: string }) =>
    request<{ releases: Release[]; next_after?: string }>(`/v1/releases${query(params)}`),
}

// sha256Hex calcula el hash del archivo en el navegador. El servidor lo vuelve
// a comprobar antes de registrar el catálogo.
export async function sha256Hex(file: File): Promise<string> {
  const buffer = await file.arrayBuffer()
  const digest = await crypto.subtle.digest('SHA-256', buffer)
  return Array.from(new Uint8Array(digest))
    .map((b) => b.toString(16).padStart(2, '0'))
    .join('')
}

// putFile sube el archivo directo a B2 con la URL firmada y reporta progreso.
export function putFile(
  url: string,
  file: File,
  onProgress: (percent: number) => void,
): Promise<void> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest()
    xhr.open('PUT', url)
    xhr.setRequestHeader('Content-Type', 'audio/mpeg')
    xhr.upload.onprogress = (event) => {
      if (event.lengthComputable) onProgress(Math.round((event.loaded / event.total) * 100))
    }
    xhr.onload = () => {
      if (xhr.status >= 200 && xhr.status < 300) resolve()
      else reject(new ApiError(`B2 rechazó la subida (${xhr.status})`, xhr.status))
    }
    xhr.onerror = () =>
      reject(
        new ApiError(
          'No se pudo conectar con B2. Revisa la red, la CSP del panel y la regla CORS del bucket.',
          0,
        ),
      )
    xhr.onabort = () => reject(new ApiError('Subida cancelada', 0))
    xhr.send(file)
  })
}
