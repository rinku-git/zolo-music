import { createContext, useContext } from 'react'
import type { Track } from './api'

export interface PlaybackState {
  queue: Track[]
  index: number
  playing: boolean
  shuffle: boolean
  repeat: 'off' | 'all' | 'one'
  source: string | null
  sourceLabel: string | null
}

export interface PlaybackActions {
  playCollection: (tracks: Track[], source: string, label: string, startIndex?: number, shuffle?: boolean) => void
  toggle: () => void
  toggleShuffle: () => void
  setQueue: (queue: Track[], index?: number) => void
  setPlaying: (playing: boolean) => void
  playAt: (index: number) => void
  removeAt: (index: number) => void
  clear: () => void
  enqueue: (tracks: Track[]) => void
  playNext: (tracks: Track[]) => void
}

export const PlaybackContext = createContext<{ state: PlaybackState; actions: PlaybackActions } | null>(null)

export function usePlayback() {
  const value = useContext(PlaybackContext)
  if (!value) throw new Error('usePlayback debe usarse dentro de Layout')
  return value
}

export function shuffleTracks(tracks: Track[], firstIndex = 0): Track[] {
  if (tracks.length < 2) return [...tracks]
  const first = tracks[firstIndex]
  const rest = tracks.filter((_, index) => index !== firstIndex)
  for (let i = rest.length - 1; i > 0; i--) {
    const j = Math.floor(Math.random() * (i + 1))
    ;[rest[i], rest[j]] = [rest[j], rest[i]]
  }
  return [first, ...rest]
}
