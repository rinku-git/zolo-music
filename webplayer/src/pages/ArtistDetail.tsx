import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useParams } from 'react-router-dom'
import { api, type Track } from '../api'
import { Cover, Icon, Skeleton } from '../components'
import { CollectionActions } from '../CollectionActions'
import TrackMenu from '../TrackMenu'
import ArtistMenu from '../ArtistMenu'
import { usePlayback } from '../playback'

export default function ArtistDetail({ onPlay }: { onPlay: (tracks: Track[], index?: number) => void }) {
  const { id = '' } = useParams()
  const queryClient = useQueryClient()
  const artist = useQuery({ queryKey:['artist',id], queryFn:()=>api.artist(id), enabled:Boolean(id) })
  const popular = useQuery({ queryKey:['artist-popular',id], queryFn:()=>api.artistPopular(id,10), enabled:Boolean(id) })
  const { actions: playbackActions } = usePlayback()

  async function toggleFollow() {
    if (!artist.data) return
    if (artist.data.following) await api.unfollowArtist(id)
    else await api.followArtist(id)
    await queryClient.invalidateQueries({queryKey:['artist',id]})
  }

  if (artist.isLoading) return <div className="mx-auto max-w-[1500px]"><div className="flex items-end gap-6"><Skeleton className="h-52 w-52 rounded-full sm:h-64 sm:w-64"/><div className="w-full max-w-lg"><Skeleton className="h-12 w-64"/><Skeleton className="mt-4 h-5 w-36"/></div></div></div>
  if (!artist.data) return <div className="py-20 text-center text-zolo-muted">No se pudo cargar este artista.</div>

  const data = artist.data
  const tracks: Track[] = (popular.data?.tracks ?? []).filter((track)=>track.has_file).map((track)=>({id:track.recording_id,title:track.title,artist:track.artists?.join(', ') || data.name,duration_ms:track.duration_ms,art_url:track.art_url,release_id:track.release_id}))

  return <div className="mx-auto max-w-[1500px]">
    <section className="-mx-4 -mt-5 flex flex-col items-center border-b border-white/6 bg-[radial-gradient(circle_at_25%_20%,rgba(255,215,0,.14),transparent_38%),linear-gradient(180deg,#1b1b1b,#090909)] px-4 pb-8 pt-7 text-center sm:-mx-6 sm:-mt-7 sm:flex-row sm:items-end sm:px-7 sm:text-left lg:-mx-8 lg:px-8">
      <Cover src={data.art_url_full ?? data.art_url} title={data.name} round className="h-52 w-52 shrink-0 shadow-[0_24px_60px_-30px_rgba(0,0,0,.95)] sm:h-64 sm:w-64" />
      <div className="mt-5 min-w-0 sm:ml-6 sm:mt-0"><p className="text-xs font-bold uppercase tracking-[.18em] text-zolo-gold">Artista</p><h1 className="mt-2 truncate text-4xl font-black sm:text-6xl">{data.name}</h1><p className="mt-3 text-sm text-zolo-muted">{data.track_count} canciones · {data.release_count} ediciones</p></div>
    </section>

    <section className="flex items-center gap-3 py-5">
      {tracks.length > 0 && <CollectionActions tracks={tracks} source={`Artista · ${data.name}`} label={data.name} onPlay={onPlay} />}
      <button onClick={()=>void toggleFollow()} className={`h-10 rounded-full border px-5 text-xs font-bold uppercase tracking-wider transition ${data.following?'border-zolo-gold bg-zolo-gold/10 text-zolo-gold':'border-white/20 text-zolo-muted hover:border-white/50 hover:text-white'}`}>{data.following?'Siguiendo':'Seguir'}</button>
      <ArtistMenu
        tracks={tracks}
        artistName={data.name}
        following={Boolean(data.following)}
        onToggleFollow={() => void toggleFollow()}
        onShuffle={() => playbackActions.playCollection(tracks, `Artista · ${data.name}`, data.name, Math.floor(Math.random() * tracks.length), true)}
      />
    </section>

    <section className="mb-10"><h2 className="mb-4 text-xl font-bold">Populares</h2><div className="overflow-hidden rounded-xl border border-white/6 bg-zolo-panel">
      {popular.isLoading ? Array.from({length:5}).map((_,i)=><div key={i} className="flex h-[68px] items-center gap-3 px-4"><Skeleton className="h-10 w-10"/><Skeleton className="h-4 flex-1"/></div>) : tracks.map((track,index)=><div key={track.id} className="group grid h-[68px] w-full grid-cols-[36px_44px_minmax(0,1fr)_58px_44px] items-center gap-3 border-b border-white/5 px-3 last:border-0 hover:bg-zolo-raised sm:grid-cols-[36px_44px_minmax(0,1fr)_80px_44px]">
        <button onClick={()=>onPlay(tracks,index)} className="text-center text-sm text-zolo-muted group-hover:text-zolo-gold" aria-label={`Reproducir ${track.title}`}><span className="group-hover:hidden">{index+1}</span><span className="hidden group-hover:inline"><Icon name="play" size={15}/></span></button>
        <button onClick={()=>onPlay(tracks,index)} className="h-11 w-11"><Cover src={track.art_url} title={track.title} className="h-11 w-11" /></button>
        <button onClick={()=>onPlay(tracks,index)} className="min-w-0 text-left"><span className="block truncate text-sm font-semibold">{track.title}</span><span className="mt-1 block truncate text-xs text-zolo-muted">{track.artist}</span></button>
        <span className="hidden text-right text-xs text-zolo-muted sm:block">{track.duration_ms ? `${Math.floor(track.duration_ms/60000)}:${String(Math.floor(track.duration_ms/1000)%60).padStart(2,'0')}`:'—'}</span>
        <TrackMenu track={track} compact />
      </div>)}
      {!popular.isLoading && tracks.length===0 && <p className="py-12 text-center text-sm text-zolo-muted">Este artista todavía no tiene pistas reproducibles.</p>}
    </div></section>

    <section><h2 className="mb-4 text-xl font-bold">Ediciones</h2><div className="grid grid-cols-2 gap-4 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 xl:grid-cols-6">
      {data.releases.map((release)=><Link key={release.id} to={`/release/${release.id}`} className="group text-left"><Cover src={release.art_url} title={release.title} className="aspect-square w-full transition group-hover:-translate-y-1"/><p className="mt-3 truncate text-sm font-bold">{release.title}</p><p className="mt-1 truncate text-xs text-zolo-muted">{release.year ? `${release.year} · `:''}{release.track_count} pistas</p></Link>)}
    </div></section>
  </div>
}
