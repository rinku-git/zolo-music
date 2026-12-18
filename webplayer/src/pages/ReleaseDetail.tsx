import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useParams } from 'react-router-dom'
import { api, type Track } from '../api'
import { usePlayback } from '../playback'
import { Cover, Icon, Skeleton } from '../components'
import { CollectionActions } from '../CollectionActions'
import TrackMenu from '../TrackMenu'
import AlbumMenu from '../AlbumMenu'

export default function ReleaseDetail({ onPlay }: { onPlay: (tracks: Track[], index?: number) => void }) {
  const { id = '' } = useParams()
  const queryClient = useQueryClient()
  const query = useQuery({ queryKey: ['release', id], queryFn: () => api.release(id), enabled: Boolean(id) })
  const release = query.data
  const { actions: playbackActions } = usePlayback()

  async function toggleFavorite() {
    if (!release) return
    if (release.favorited) await api.removeReleaseFavorite(release.id)
    else await api.addReleaseFavorite(release.id)
    await queryClient.invalidateQueries({ queryKey: ['release', id] })
  }

  if (query.isLoading) return <div className="mx-auto max-w-[1500px]"><div className="flex flex-col items-center gap-6 sm:flex-row"><Skeleton className="h-64 w-64 max-w-full sm:h-72 sm:w-72" /><div className="w-full max-w-lg"><Skeleton className="h-4 w-24" /><Skeleton className="mt-4 h-12 w-full" /><Skeleton className="mt-3 h-5 w-48" /></div></div></div>
  if (!release) return <div className="py-20 text-center text-zolo-muted">No se pudo cargar esta edición.</div>

  const playable = release.tracks.filter((track) => track.has_file && track.recording_id)
  const tracks: Track[] = playable.map((track) => ({ id: track.recording_id, title: track.title, artist: track.artists?.join(', ') || release.album_artist?.name || 'Zolo', duration_ms: track.duration_ms, art_url: release.art_url }))
  const multiDisc = release.disc_count > 1 || new Set(release.tracks.map((track) => track.disc_no ?? 1)).size > 1

  function typeLabel(type: string) { return ({ album:'Álbum', single:'Single', ep:'EP', compilation:'Recopilación' } as Record<string,string>)[type] ?? 'Edición' }

  return <div className="mx-auto max-w-[1500px]">
    <section className="-mx-4 -mt-5 flex flex-col items-center border-b border-white/6 bg-[radial-gradient(circle_at_25%_20%,rgba(255,215,0,.12),transparent_35%),linear-gradient(180deg,#1a1a1a,#090909)] px-4 pb-8 pt-7 text-center sm:-mx-6 sm:-mt-7 sm:flex-row sm:items-end sm:px-7 sm:text-left lg:-mx-8 lg:px-8">
      <Cover src={release.art_url} title={release.title} className="h-52 w-52 shrink-0 shadow-[0_24px_60px_-30px_rgba(0,0,0,.95)] sm:h-64 sm:w-64" />
      <div className="mt-5 min-w-0 sm:ml-6 sm:mt-0"><p className="text-xs font-bold uppercase tracking-[.18em] text-zolo-gold">{typeLabel(release.type)}</p><h1 className="mt-2 text-3xl font-black leading-tight sm:text-5xl lg:text-6xl">{release.title}</h1><p className="mt-3 text-sm text-zolo-muted"><span className="font-bold text-zolo-text">{release.album_artist?.name ?? 'Zolo'}</span>{release.year ? ` · ${release.year}` : ''} · {release.track_count} pistas</p></div>
    </section>

    <section className="flex items-center gap-3 py-5">
      {tracks.length > 0 && <CollectionActions tracks={tracks} source={`Álbum · ${release.title}`} label={release.title} onPlay={onPlay} />}
      <button onClick={() => void toggleFavorite()} className={`flex h-11 w-11 items-center justify-center rounded-full border ${release.favorited ? 'border-zolo-gold text-zolo-gold' : 'border-white/15 text-zolo-muted hover:border-white/40 hover:text-white'}`} aria-label={release.favorited ? 'Quitar de favoritos' : 'Agregar a favoritos'}><Icon name="heart" size={19}/></button>
      <AlbumMenu
        tracks={tracks}
        favorited={Boolean(release.favorited)}
        artistId={release.album_artist?.id}
        artistName={release.album_artist?.name}
        title={release.title}
        onToggleFavorite={() => void toggleFavorite()}
        onShuffle={() => playbackActions.playCollection(tracks, `Álbum · ${release.title}`, release.title, Math.floor(Math.random() * tracks.length), true)}
      />
    </section>

    <section className="overflow-hidden rounded-xl border border-white/6 bg-zolo-panel">
      {release.tracks.length === 0 && <p className="py-14 text-center text-sm text-zolo-muted">Esta edición todavía no tiene pistas.</p>}
      {release.tracks.map((track, index) => {
        const disc = track.disc_no ?? 1
        const previousDisc = index > 0 ? (release.tracks[index-1].disc_no ?? 1) : null
        const showDisc = multiDisc && disc !== previousDisc
        const playableIndex = playable.findIndex((item) => item.id === track.id)
        return <div key={track.id}>
          {showDisc && <div className="border-b border-white/5 bg-black/20 px-4 py-3 text-xs font-bold uppercase tracking-wider text-zolo-muted">Disco {disc}</div>}
          <div className="group grid h-[68px] w-full grid-cols-[36px_44px_minmax(0,1fr)_58px_44px] items-center gap-3 px-3 text-left transition hover:bg-zolo-raised sm:grid-cols-[36px_44px_minmax(0,1fr)_80px_44px]">
            <button disabled={!track.has_file} onClick={() => playableIndex >= 0 && onPlay(tracks, playableIndex)} className="text-center text-sm text-zolo-muted group-hover:text-zolo-gold disabled:opacity-45" aria-label={`Reproducir ${track.title}`}><span className="group-hover:hidden">{track.track_no ?? index + 1}</span><span className="hidden group-hover:inline"><Icon name="play" size={15}/></span></button>
            <button disabled={!track.has_file} onClick={() => playableIndex >= 0 && onPlay(tracks, playableIndex)} className="h-11 w-11 disabled:opacity-45"><Cover src={release.art_url} title={track.title} className="h-11 w-11" /></button>
            <button disabled={!track.has_file} onClick={() => playableIndex >= 0 && onPlay(tracks, playableIndex)} className="min-w-0 text-left disabled:opacity-45"><span className="block truncate text-sm font-semibold">{track.title}</span><span className="mt-1 block truncate text-xs text-zolo-muted">{track.artists?.join(', ') || release.album_artist?.name || 'Zolo'}</span></button>
            <span className="hidden text-right text-xs text-zolo-muted sm:block">{track.duration_ms ? `${Math.floor(track.duration_ms/60000)}:${String(Math.floor(track.duration_ms/1000)%60).padStart(2,'0')}` : '—'}</span>
            <TrackMenu track={{ id: track.recording_id, title: track.title, artist: track.artists?.join(', ') || release.album_artist?.name || 'Zolo', duration_ms: track.duration_ms, art_url: release.art_url, release_id: release.id }} compact />
          </div>
        </div>
      })}
    </section>
  </div>
}
