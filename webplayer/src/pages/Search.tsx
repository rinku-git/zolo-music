import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { api, type Track } from '../api'
import { Cover, Icon, Skeleton } from '../components'
import TrackMenu from '../TrackMenu'

export default function Search({ onPlay }: { onPlay: (tracks: Track[], index?: number) => void }) {
  const [term, setTerm] = useState('')
  const [query, setQuery] = useState('')
  useEffect(() => { const timer = window.setTimeout(() => setQuery(term.trim()), 350); return () => window.clearTimeout(timer) }, [term])
  const result = useQuery({ queryKey: ['search', query], queryFn: () => api.search(query, 40), enabled: query.length >= 2 })

  return (
    <div className="mx-auto max-w-[1500px]">
      <header className="mb-7"><h1 className="text-3xl font-black">Buscar</h1></header>
      <div className="relative mb-8 max-w-xl">
        <div className="absolute left-4 top-1/2 -translate-y-1/2 text-zolo-muted"><Icon name="search" size={20}/></div>
        <input value={term} onChange={(e)=>setTerm(e.target.value)} autoFocus placeholder="¿Qué quieres escuchar?" className="h-13 w-full rounded-full border border-white/8 bg-zolo-raised pl-12 pr-5 text-sm outline-none transition placeholder:text-zolo-dim focus:border-zolo-gold/60" />
      </div>

      {!query ? (
        <div><h2 className="mb-4 text-xl font-bold">Explora tu biblioteca</h2><div className="grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-4">{['Álbumes','Artistas','Canciones','Favoritos','Recientes','Listas'].map((title,index)=><button key={title} className="relative h-28 overflow-hidden rounded-xl p-5 text-left text-lg font-black" style={{background:`linear-gradient(135deg, hsl(${42+index*24} 55% ${18+index*2}%), #181818)`}}><span>{title}</span></button>)}</div></div>
      ) : result.isLoading ? (
        <div className="grid grid-cols-2 gap-4 sm:grid-cols-3 lg:grid-cols-5"><Skeleton className="h-52"/><Skeleton className="h-52"/><Skeleton className="h-52"/><Skeleton className="h-52"/><Skeleton className="h-52"/></div>
      ) : (
        <div>
          {result.data?.artists?.length ? <><h2 className="mb-4 text-xl font-bold">Artistas</h2><div className="mb-9 grid grid-cols-2 gap-4 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 xl:grid-cols-6">{result.data.artists.map((artist)=><Link key={artist.id} to={`/artist/${artist.id}`} className="group text-left"><Cover src={artist.art_url_full ?? artist.art_url} title={artist.name} round className="aspect-square w-full transition group-hover:-translate-y-1"/><p className="mt-3 truncate text-center text-sm font-bold">{artist.name}</p></Link>)}</div></> : null}
          {result.data?.recordings?.length ? <><h2 className="mb-4 text-xl font-bold">Canciones</h2><div className="mb-9 overflow-hidden rounded-xl border border-white/6 bg-zolo-panel">{result.data.recordings.map((track,index)=><div key={track.id} className="group grid h-[68px] w-full grid-cols-[44px_minmax(0,1fr)_44px] items-center gap-3 border-b border-white/5 px-3 last:border-0 hover:bg-zolo-raised"><button onClick={()=>onPlay(result.data!.recordings,index)} className="h-11 w-11"><Cover src={track.art_url} title={track.title} className="h-11 w-11"/></button><button onClick={()=>onPlay(result.data!.recordings,index)} className="min-w-0 text-left"><span className="block truncate text-sm font-semibold">{track.title}</span><span className="mt-1 block truncate text-xs text-zolo-muted">{track.artist}</span></button><TrackMenu track={track} compact /></div>)}</div></> : (!result.data?.artists?.length ? <p className="py-16 text-center text-sm text-zolo-muted">No encontramos coincidencias para “{query}”</p> : null)}
        </div>
      )}
    </div>
  )
}
