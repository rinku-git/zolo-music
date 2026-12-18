import { Icon } from './components'
import { usePlayback } from './playback'
import type { Track } from './api'

export function CollectionActions({
  tracks,
  source,
  label,
  onPlay,
}: {
  tracks: Track[]
  source: string
  label: string
  onPlay?: (tracks: Track[], index?: number) => void
}) {
  const { state, actions } = usePlayback()
  const ids = new Set(tracks.map((track) => track.id))
  const active = state.queue.length > 0 && state.queue.some((track) => ids.has(track.id))
  const isPlaying = active && state.playing
  const shuffleActive = active && state.shuffle

  const playAll = () => {
    if (onPlay) onPlay(tracks, 0)
    actions.playCollection(tracks, source, label, 0, false)
  }

  const shuffle = () => {
    if (onPlay) onPlay(tracks, 0)
    actions.playCollection(tracks, source, label, Math.floor(Math.random() * tracks.length), true)
  }

  return <div className="flex items-center gap-3">
    <button
      onClick={() => active ? actions.toggle() : playAll()}
      className="flex h-12 w-12 items-center justify-center rounded-full bg-zolo-gold text-black shadow-[0_10px_30px_-12px_rgba(255,215,0,.8)] transition hover:scale-105"
      aria-label={isPlaying ? 'Pausar colección' : 'Reproducir colección'}
    >
      <Icon name={isPlaying ? 'pause' : 'play'} size={20}/>
    </button>
    <button
      onClick={() => active ? actions.toggleShuffle() : shuffle()}
      className={`flex h-11 w-11 items-center justify-center rounded-full border transition ${shuffleActive ? 'border-zolo-gold bg-zolo-gold/10 text-zolo-gold' : 'border-white/15 text-zolo-muted hover:border-white/40 hover:text-white'}`}
      aria-label={shuffleActive ? 'Desactivar aleatorio' : 'Activar aleatorio'}
    ><Icon name="shuffle" size={18}/></button>
  </div>
}
