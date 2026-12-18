import { useQuery } from '@tanstack/react-query'
import { api } from '../api'
import { Cover, Skeleton } from '../components'

export default function Library() {
  const releases = useQuery({ queryKey: ['library-releases'], queryFn: () => api.releases(50) })

  return (
    <div className="mx-auto max-w-[1500px]">
      <header className="mb-7">
        <p className="text-sm text-zolo-gold">Colección completa</p>
        <h1 className="mt-1 text-3xl font-black">Tu biblioteca</h1>
      </header>

      <div className="mb-9 flex gap-2">
        <button className="rounded-full bg-zolo-gold px-4 py-2 text-xs font-bold text-black">Todo</button>
        <button className="rounded-full bg-zolo-raised px-4 py-2 text-xs font-bold text-zolo-muted">Álbumes</button>
        <button className="rounded-full bg-zolo-raised px-4 py-2 text-xs font-bold text-zolo-muted">Artistas</button>
      </div>

      <h2 className="mb-4 text-xl font-bold">Ediciones</h2>
      <div className="grid grid-cols-2 gap-4 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 xl:grid-cols-6">
        {releases.isLoading
          ? Array.from({ length: 12 }).map((_, index) => <Skeleton key={index} className="aspect-[4/5]" />)
          : releases.data?.releases.map((release) => (
              <button key={release.id} className="group text-left">
                <Cover src={release.art_url} title={release.title} className="aspect-square w-full transition group-hover:-translate-y-1" />
                <p className="mt-3 truncate text-sm font-bold">{release.title}</p>
                <p className="mt-1 truncate text-xs text-zolo-muted">
                  {release.album_artist?.name ?? 'Zolo'} · {release.track_count} pistas
                </p>
              </button>
            ))}
      </div>
    </div>
  )
}
