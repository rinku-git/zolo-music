import { useQuery, useQueryClient } from '@tanstack/react-query'
import { api, type Track } from '../api'
import { Cover, Icon, Skeleton } from '../components'

export default function Favorites({ onPlay }: { onPlay: (tracks: Track[], index?: number) => void }) {
  const queryClient = useQueryClient()
  const query = useQuery({ queryKey: ['favorites'], queryFn: api.favorites })
  const favoriteReleases = useQuery({ queryKey: ['favorite-releases'], queryFn: api.favoriteReleases })

  async function remove(id: string) {
    await api.removeFavorite(id)
    await queryClient.invalidateQueries({ queryKey: ['favorites'] })
  }

  return (
    <div className="mx-auto max-w-[1500px]">
      <header className="mb-7"><p className="text-sm text-zolo-gold">Tus pistas y álbumes</p><h1 className="mt-1 text-3xl font-black">Favoritos</h1></header>
      <h2 className="mb-4 text-xl font-bold">Canciones</h2>
      <div className="mb-10 overflow-hidden rounded-xl border border-white/6 bg-zolo-panel">
        {query.isLoading ? Array.from({ length: 6 }).map((_, i) => <div key={i} className="flex h-16 items-center gap-3 px-4"><Skeleton className="h-10 w-10" /><Skeleton className="h-4 flex-1" /></div>) :
          query.data?.recordings.map((track, index) => (
            <div key={track.id} className="group grid h-[68px] grid-cols-[32px_44px_minmax(0,1fr)_48px] items-center gap-3 border-b border-white/5 px-3 last:border-0 hover:bg-zolo-raised sm:grid-cols-[32px_44px_minmax(0,1fr)_80px_48px]">
              <button onClick={() => onPlay(query.data!.recordings, index)} className="text-xs text-zolo-muted group-hover:text-zolo-gold"><span className="group-hover:hidden">{index + 1}</span><span className="hidden group-hover:inline"><Icon name="play" size={16} /></span></button>
              <Cover src={track.art_url} title={track.title} className="h-11 w-11" />
              <button onClick={() => onPlay(query.data!.recordings, index)} className="min-w-0 text-left"><p className="truncate text-sm font-semibold">{track.title}</p><p className="mt-1 truncate text-xs text-zolo-muted">{track.artist}</p></button>
              <span className="hidden text-right text-xs text-zolo-muted sm:block">{track.duration_ms ? `${Math.floor(track.duration_ms / 60000)}:${String(Math.floor(track.duration_ms / 1000) % 60).padStart(2, '0')}` : '—'}</span>
              <button onClick={() => void remove(track.id)} className="flex justify-center text-zolo-gold" aria-label="Quitar de favoritos"><Icon name="heart" size={18} /></button>
            </div>
          ))}
        {!query.isLoading && !query.data?.recordings.length && <p className="px-6 py-12 text-center text-sm text-zolo-muted">Aún no tienes canciones favoritas</p>}
      </div>

      <h2 className="mb-4 text-xl font-bold">Álbumes favoritos</h2>
      <div className="grid grid-cols-2 gap-4 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 xl:grid-cols-6">
        {favoriteReleases.data?.releases.map((release) => <button key={release.id} className="group text-left"><Cover src={release.art_url} title={release.title} className="aspect-square w-full transition group-hover:-translate-y-1" /><p className="mt-3 truncate text-sm font-bold">{release.title}</p><p className="mt-1 truncate text-xs text-zolo-muted">{release.album_artist?.name ?? 'Zolo'}</p></button>)}
      </div>
    </div>
  )
}
