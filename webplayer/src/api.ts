import { useSyncExternalStore } from 'react'

export type Role = 'admin' | 'listener'
export interface User { id: string; username: string; role: Role; disabled: boolean; totp_enabled: boolean }
export interface AuthSession { accessToken: string; refreshToken: string; accessExpiresAt: string; refreshExpiresAt: string; user: User }
interface TokenResponse { access_token: string; refresh_token: string; expires_at: string; refresh_expires_at: string; user: User }
export interface Artist { id: string; name: string; sort_name?: string; release_count: number; has_art: boolean; image_sha256?: string; art_url?: string; art_url_full?: string }
export interface Release { id: string; title: string; type: string; year?: number; album_artist?: { id: string; name: string }; track_count: number; has_art: boolean; art_url?: string }
export interface Track { id: string; title: string; artist: string; artists?: string[]; duration_ms?: number; art_url?: string; release_id?: string }
export interface SearchResult { artists: Artist[]; releases: Release[]; recordings: Track[] }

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
  search: (q: string, limit = 30) => request<SearchResult>(`/v1/search?q=${encodeURIComponent(q)}&limit=${limit}`),
  favorites: () => request<{ recordings: Track[] }>('/v1/favorites'),
  favoriteReleases: () => request<{ releases: Release[] }>('/v1/favorites/releases'),
  addFavorite: (id: string) => request<void>(`/v1/favorites/${id}`, { method: 'PUT' }),
  removeFavorite: (id: string) => request<void>(`/v1/favorites/${id}`, { method: 'DELETE' }),
  recent: (limit = 12) => request<{ recordings: Track[] }>(`/v1/history/recent?limit=${limit}`),
  playback: (id: string) => request<{ url: string }>(`/v1/recordings/${id}/playback`),
}
