import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from 'react-router-dom'
import { api, type Track } from '../api'
import { Cover, Icon, Skeleton } from '../components'
import TrackMenu from '../TrackMenu'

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
          (() => {
            const items: Track[] = (query.data?.favorites ?? []).map((track) => ({
              id: track.id,
              title: track.title,
              artist: track.artists?.join(', ') || 'Zolo',
              artists: track.artists,
              duration_ms: track.duration_ms,
              art_url: track.art_url,
            }))
            return items.map((item, index) => (
              <div key={item.id} className="group grid h-[68px] grid-cols-[32px_44px_minmax(0,1fr)_48px] items-center gap-3 border-b border-white/5 px-3 last:border-0 hover:bg-zolo-raised sm:grid-cols-[32px_44px_minmax(0,1fr)_80px_48px]">
                <button onClick={() => onPlay(items, index)} className="text-xs text-zolo-muted group-hover:text-zolo-gold"><span className="group-hover:hidden">{index + 1}</span><span className="hidden group-hover:inline"><Icon name="play" size={16} /></span></button>
                <Cover src={item.art_url} title={item.title} className="h-11 w-11" />
                <button onClick={() => onPlay(items, index)} className="min-w-0 text-left"><p className="truncate text-sm font-semibold">{item.title}</p><p className="mt-1 truncate text-xs text-zolo-muted">{item.artist}</p></button>
                <span className="hidden text-right text-xs text-zolo-muted sm:block">{item.duration_ms ? `${Math.floor(item.duration_ms / 60000)}:${String(Math.floor(item.duration_ms / 1000) % 60).padStart(2, '0')}` : '—'}</span>
                <div className="flex items-center justify-end"><TrackMenu track={item} compact /></div>
              </div>
            ))
          })()
        }
        {!query.isLoading && !query.data?.favorites.length && <p className="px-6 py-12 text-center text-sm text-zolo-muted">Aún no tienes canciones favoritas</p>}
      </div>

      <h2 className="mb-4 text-xl font-bold">Álbumes favoritos</h2>
      <div className="grid grid-cols-2 gap-4 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 xl:grid-cols-6">
        {favoriteReleases.data?.releases.map((release) => <Link key={release.id} to={`/release/${release.id}`} className="group text-left"><Cover src={release.art_url} title={release.title} className="aspect-square w-full transition group-hover:-translate-y-1" /><p className="mt-3 truncate text-sm font-bold">{release.title}</p><p className="mt-1 truncate text-xs text-zolo-muted">{release.album_artist?.name ?? 'Zolo'}</p></Link>)}
      </div>
    </div>
  )
}
