import { useSyncExternalStore } from 'react'

export type Role = 'admin' | 'listener'
export interface User { id: string; username: string; role: Role; disabled: boolean; totp_enabled: boolean }
export interface AuthSession { accessToken: string; refreshToken: string; accessExpiresAt: string; refreshExpiresAt: string; user: User }
interface TokenResponse { access_token: string; refresh_token: string; expires_at: string; refresh_expires_at: string; user: User }
export interface Artist { id: string; name: string; sort_name?: string; release_count: number; has_art: boolean; image_sha256?: string; art_url?: string; art_url_full?: string }
export interface Release { id: string; title: string; type: string; year?: number; album_artist?: { id: string; name: string }; track_count: number; has_art: boolean; art_url?: string }
export interface Track { id: string; title: string; artist: string; artists?: string[]; duration_ms?: number; art_url?: string; release_id?: string }
export interface RecentTrack { id: string; title: string; artists?: string[]; duration_ms?: number; has_file: boolean; art_url?: string; played_at?: string }
export interface SearchResult { artists: Artist[]; releases: Release[]; recordings: Track[] }
export interface ReleaseTrack { id: string; recording_id: string; title: string; artists?: string[]; disc_no?: number; track_no?: number; duration_ms?: number; has_file: boolean }
export interface ReleaseDetail extends Release { disc_count: number; tracks: ReleaseTrack[]; favorited: boolean }
export interface ArtistDetail extends Artist { track_count: number; art_url_full?: string; following: boolean; releases: Release[] }
export interface PopularTrack { recording_id: string; title: string; artists?: string[]; duration_ms?: number; has_file: boolean; release_id?: string; release_title?: string; art_url?: string }
export interface RecordingDetail { id: string; title: string; duration_ms?: number; genre?: string; artists: { id: string; name: string }[]; appearances: { release_id: string; title: string; type: string; year?: number; album_artist?: { id: string; name: string }; disc_no?: number; track_no?: number }[]; has_file: boolean }
export interface Playlist { id: string; title: string; description?: string; item_count: number; art_url?: string; created_at?: string; updated_at?: string }
export interface PlaylistItem { id: string; recording_id: string; position: number; title: string; artists?: string[]; duration_ms?: number; has_file: boolean; art_url?: string }
export interface PlaylistDetail extends Playlist { items: PlaylistItem[] }
export interface FollowedArtist { id: string; name: string; sort_name?: string; release_count: number; has_art: boolean; image_sha256?: string; art_url?: string; art_url_full?: string }

export class ApiError extends Error { constructor(message: string, public status: number, public code?: string) { super(message); this.name = 'ApiError' } }

const STORAGE_KEY = 'zolo.player.session'
const API_BASE = (import.meta.env.VITE_API_BASE ?? 'https://musicapp-api-production.up.railway.app').replace(/\/+$/, '')

export function normalizeMediaUrl(url?: string): string | undefined {
  if (!url) return undefined
  if (/^(https?:|blob:|data:)/.test(url)) return url
  return `${API_BASE}${url.startsWith('/') ? '' : '/'}${url}`
}
let current: AuthSession | null = readStored()
const listeners = new Set<() => void>()
let refreshing: Promise<boolean> | null = null

function readStored(): AuthSession | null { try { const raw = localStorage.getItem(STORAGE_KEY); if (!raw) return null; const value = JSON.parse(raw) as AuthSession; return value.accessToken && value.refreshToken && value.user ? value : null } catch { return null } }
function emit() { listeners.forEach((listener) => listener()) }
function store(value: AuthSession | null) { current = value; value ? localStorage.setItem(STORAGE_KEY, JSON.stringify(value)) : localStorage.removeItem(STORAGE_KEY); emit() }
export function getSession() { return current }
export function useSession() { return useSyncExternalStore((listener) => { listeners.add(listener); return () => listeners.delete(listener) }, getSession, () => null) }

async function problem(response: Response) { let message = response.statusText || `HTTP ${response.status}`; let code: string | undefined; try { const body = await response.json() as { detail?: string; title?: string; code?: string }; message = body.detail ?? body.title ?? message; code = body.code } catch {} return new ApiError(message, response.status, code) }
async function refresh(): Promise<boolean> { if (!current) return false; if (!refreshing) { refreshing = (async () => { const res = await fetch(`${API_BASE}/v1/auth/refresh`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ refresh_token: current?.refreshToken, device_name: 'Zolo Web', platform: 'web-player' }) }); if (!res.ok) { store(null); return false }; const body = await res.json() as TokenResponse; store({ accessToken: body.access_token, refreshToken: body.refresh_token, accessExpiresAt: body.expires_at, refreshExpiresAt: body.refresh_expires_at, user: body.user }); return true })().finally(() => { refreshing = null }) } return refreshing }

export async function request<T>(path: string, init: RequestInit = {}, retry = true): Promise<T> { const headers = new Headers(init.headers); if (init.body && !(init.body instanceof FormData) && !headers.has('Content-Type')) headers.set('Content-Type', 'application/json'); if (current) headers.set('Authorization', `Bearer ${current.accessToken}`); const response = await fetch(`${API_BASE}${path}`, { ...init, headers }); if (response.status === 401 && retry && current) { if (await refresh()) return request<T>(path, init, false) }; if (!response.ok) throw await problem(response); if (response.status === 204) return undefined as T; const text = await response.text(); return text ? JSON.parse(text) as T : undefined as T }

export async function login(input: { username: string; password: string }): Promise<AuthSession> { const response = await fetch(`${API_BASE}/v1/auth/login`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ username: input.username, password: input.password, device_name: 'Zolo Web', platform: 'web-player' }) }); if (!response.ok) throw await problem(response); const body = await response.json() as TokenResponse; if (body.user.role !== 'listener') { throw new ApiError('Esta aplicación es exclusiva para oyentes.', 403, 'listener_only') }; const session: AuthSession = { accessToken: body.access_token, refreshToken: body.refresh_token, accessExpiresAt: body.expires_at, refreshExpiresAt: body.refresh_expires_at, user: body.user }; store(session); return session }
export async function logout() { try { await request('/v1/auth/logout', { method: 'POST' }, false) } catch {} store(null) }

export const api = {
  artists: (limit = 20) => request<{ artists: Artist[] }>(`/v1/artists?limit=${limit}&with_releases=1`),
  releases: (limit = 20, sort = 'newest') => request<{ releases: Release[] }>(`/v1/releases?limit=${limit}&sort=${sort}`),
  artist: (id: string) => request<ArtistDetail>(`/v1/artists/${id}`),
  artistPopular: (id: string, limit = 10) => request<{ tracks: PopularTrack[] }>(`/v1/artists/${id}/popular?limit=${limit}`),
  followArtist: (id: string) => request<void>(`/v1/artists/${id}/follow`, { method: 'PUT' }),
  unfollowArtist: (id: string) => request<void>(`/v1/artists/${id}/follow`, { method: 'DELETE' }),
  release: (id: string) => request<ReleaseDetail>(`/v1/releases/${id}`),
  addReleaseFavorite: (id: string) => request<void>(`/v1/releases/${id}/favorite`, { method: 'PUT' }),
  removeReleaseFavorite: (id: string) => request<void>(`/v1/releases/${id}/favorite`, { method: 'DELETE' }),
  search: (q: string, limit = 30) => request<SearchResult>(`/v1/search?q=${encodeURIComponent(q)}&limit=${limit}`),
  favorites: () => request<{ favorites: Track[] }>('/v1/favorites'),
  favoriteReleases: () => request<{ releases: Release[] }>('/v1/favorites/releases'),
  recording: (id: string) => request<RecordingDetail>(`/v1/recordings/${id}`),
  playlists: () => request<{ playlists: Playlist[] }>('/v1/playlists'),
  playlist: (id: string) => request<PlaylistDetail>(`/v1/playlists/${id}`),
  updatePlaylist: (id: string, patch: { title?: string; description?: string }) => request<Playlist>(`/v1/playlists/${id}`, { method: 'PATCH', body: JSON.stringify(patch) }),
  deletePlaylist: (id: string) => request<void>(`/v1/playlists/${id}`, { method: 'DELETE' }),
  removePlaylistItem: (playlistId: string, itemId: string) => request<void>(`/v1/playlists/${playlistId}/items/${itemId}`, { method: 'DELETE' }),
  followedArtists: () => request<{ artists: FollowedArtist[] }>('/v1/library/artists'),
  createPlaylist: (title: string) => request<Playlist>('/v1/playlists', { method: 'POST', body: JSON.stringify({ title }) }),
  addPlaylistItem: (playlistId: string, recordingId: string) => request<{ id: string }>(`/v1/playlists/${playlistId}/items`, { method: 'POST', body: JSON.stringify({ recording_id: recordingId }) }),
  addFavorite: (id: string) => request<void>(`/v1/favorites/${id}`, { method: 'PUT' }),
  removeFavorite: (id: string) => request<void>(`/v1/favorites/${id}`, { method: 'DELETE' }),
  recent: (limit = 12) => request<{ tracks: RecentTrack[] }>(`/v1/history/recent?limit=${limit}`),
  recordPlay: (events: Array<{ recording_id: string; played_at: string; ms_played: number; completed: boolean; client_event_id: string }>) =>
    request<{ accepted: number }>('/v1/history/plays', { method: 'POST', body: JSON.stringify({ events }) }),
  playback: (id: string) => request<{ url: string }>(`/v1/recordings/${id}/playback`),
}
