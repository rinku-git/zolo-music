import { useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useSearchParams } from 'react-router-dom'
import { api, type Track } from '../api'
import { Cover, Icon, Skeleton } from '../components'
import TrackMenu from '../TrackMenu'

const tabs = [
  { id: 'playlists', label: 'Listas' },
  { id: 'albums', label: 'Álbumes' },
  { id: 'artists', label: 'Artistas' },
  { id: 'songs', label: 'Canciones' },
] as const

type Tab = typeof tabs[number]['id']

export default function Library({ onPlay }: { onPlay: (tracks: Track[], index?: number) => void }) {
  const [searchParams] = useSearchParams()
  const initialTab = searchParams.get('tab') as Tab | null
  const [tab, setTab] = useState<Tab>(tabs.some((item) => item.id === initialTab) ? initialTab! : 'playlists')
  const playlists = useQuery({ queryKey:['library-playlists'], queryFn:api.playlists })
  const albums = useQuery({ queryKey:['library-albums'], queryFn:api.favoriteReleases })
  const artists = useQuery({ queryKey:['library-followed-artists'], queryFn:api.followedArtists })
  const songs = useQuery({ queryKey:['library-favorite-songs'], queryFn:api.favorites })

  return <div className="mx-auto max-w-[1500px]">
    <header className="mb-7"><p className="text-sm text-zolo-gold">Colección personal</p><h1 className="mt-1 text-3xl font-black tracking-tight sm:text-4xl">Tu biblioteca</h1></header>

    <div className="mb-7 flex gap-2 overflow-x-auto pb-1">
      {tabs.map((item)=><button key={item.id} onClick={()=>setTab(item.id)} className={`shrink-0 rounded-full px-4 py-2 text-xs font-bold transition ${tab===item.id?'bg-zolo-gold text-black':'bg-zolo-raised text-zolo-muted hover:text-white'}`}>{item.label}</button>)}
    </div>

    {tab==='playlists' && <PlaylistsView query={playlists.data?.playlists} loading={playlists.isLoading} />}
    {tab==='albums' && <AlbumsView query={albums.data?.releases} loading={albums.isLoading} />}
    {tab==='artists' && <ArtistsView query={artists.data?.artists} loading={artists.isLoading} />}
    {tab==='songs' && <SongsView query={songs.data?.favorites.map((track) => ({ id: track.id, title: track.title, artist: track.artists?.join(', ') || 'Zolo', artists: track.artists, duration_ms: track.duration_ms, art_url: track.art_url }))} loading={songs.isLoading} onPlay={onPlay} />}
  </div>
}

function PlaylistsView({ query, loading }: { query?: { id:string; title:string; item_count:number; art_url?:string }[]; loading:boolean }) {
  const queryClient = useQueryClient()
  const [creating, setCreating] = useState(false)
  const [name, setName] = useState('')
  const [busy, setBusy] = useState(false)
  async function create() { if (!name.trim()) return; setBusy(true); try { await api.createPlaylist(name.trim()); setName(''); setCreating(false); await queryClient.invalidateQueries({ queryKey:['library-playlists'] }) } finally { setBusy(false); } }
  return <section><div className="mb-5 flex items-end justify-between"><div><h2 className="text-xl font-bold">Tus listas</h2><p className="mt-1 text-xs text-zolo-muted">Organiza tu música a tu manera</p></div><button onClick={()=>setCreating(true)} className="flex h-10 items-center gap-2 rounded-full bg-zolo-gold px-4 text-xs font-black text-black"><span className="text-lg leading-none">+</span>Nueva lista</button></div>{creating && <div className="mb-5 flex gap-2 rounded-xl border border-zolo-gold/20 bg-zolo-raised p-3"><input value={name} onChange={(e)=>setName(e.target.value)} autoFocus placeholder="Nombre de la lista" className="h-11 min-w-0 flex-1 rounded-lg border border-white/10 bg-zolo-black px-3 text-sm outline-none focus:border-zolo-gold/60"/><button disabled={busy||!name.trim()} onClick={()=>void create()} className="h-11 rounded-lg bg-zolo-gold px-4 text-xs font-black text-black disabled:opacity-40">Crear</button><button onClick={()=>setCreating(false)} className="h-11 px-2 text-zolo-muted">Cancelar</button></div>}<div className="grid grid-cols-2 gap-4 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 xl:grid-cols-6">{loading ? Array.from({length:6}).map((_,i)=><Skeleton key={i} className="aspect-[4/5]"/>):query?.map((playlist)=><Link key={playlist.id} to={`/playlist/${playlist.id}`} className="group text-left"><div className="relative aspect-square overflow-hidden rounded-xl bg-[linear-gradient(145deg,#2a260f,#181818_58%,#101010)] shadow-[0_16px_30px_-24px_rgba(0,0,0,.9)] transition group-hover:-translate-y-1"><Cover src={playlist.art_url} title={playlist.title} className="h-full w-full rounded-none"/><span className="absolute bottom-3 right-3 flex h-10 w-10 translate-y-2 items-center justify-center rounded-full bg-zolo-gold text-black opacity-0 shadow-lg transition group-hover:translate-y-0 group-hover:opacity-100"><Icon name="play" size={18}/></span></div><p className="mt-3 truncate text-sm font-bold">{playlist.title}</p><p className="mt-1 text-xs text-zolo-muted">{playlist.item_count} pistas</p></Link>)}</div>{!loading&&!query?.length&&<EmptyState icon="queue" title="Todavía no tienes listas" text="Crea tu primera lista y organiza tus canciones." />}</section>
}

function AlbumsView({ query, loading }: { query?: { id:string; title:string; album_artist?:{name:string}; track_count:number; art_url?:string }[]; loading:boolean }) {
  return <section><div className="mb-5"><h2 className="text-xl font-bold">Álbumes favoritos</h2><p className="mt-1 text-xs text-zolo-muted">Tus ediciones guardadas</p></div><div className="grid grid-cols-2 gap-4 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 xl:grid-cols-6">{loading?Array.from({length:6}).map((_,i)=><Skeleton key={i} className="aspect-[4/5]"/>):query?.map((album)=><Link key={album.id} to={`/release/${album.id}`} className="group text-left"><Cover src={album.art_url} title={album.title} className="aspect-square w-full shadow-[0_16px_30px_-24px_rgba(0,0,0,.9)] transition group-hover:-translate-y-1"/><p className="mt-3 truncate text-sm font-bold">{album.title}</p><p className="mt-1 truncate text-xs text-zolo-muted">{album.album_artist?.name||'Zolo'} · {album.track_count} pistas</p></Link>)}</div>{!loading&&!query?.length&&<EmptyState icon="album" title="Sin álbumes favoritos" text="Guarda álbumes desde su detalle." />}</section>
}

function ArtistsView({ query, loading }: { query?: { id:string; name:string; art_url_full?:string; art_url?:string; release_count:number }[]; loading:boolean }) {
  return <section><div className="mb-5"><h2 className="text-xl font-bold">Artistas que sigues</h2><p className="mt-1 text-xs text-zolo-muted">Tus artistas favoritos</p></div><div className="grid grid-cols-2 gap-4 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 xl:grid-cols-6">{loading?Array.from({length:6}).map((_,i)=><Skeleton key={i} className="aspect-square rounded-full"/>):query?.map((artist)=><Link key={artist.id} to={`/artist/${artist.id}`} className="group text-left"><Cover src={artist.art_url_full||artist.art_url} title={artist.name} round className="aspect-square w-full transition group-hover:-translate-y-1"/><p className="mt-3 truncate text-center text-sm font-bold">{artist.name}</p><p className="mt-1 text-center text-xs text-zolo-muted">{artist.release_count} ediciones</p></Link>)}</div>{!loading&&!query?.length&&<EmptyState icon="artist" title="Aún no sigues artistas" text="Sigue artistas para encontrarlos aquí." />}</section>
}

function SongsView({ query, loading, onPlay }: { query?: Track[]; loading:boolean; onPlay:(tracks:Track[],index?:number)=>void }) {
  return <section><div className="mb-5"><h2 className="text-xl font-bold">Canciones favoritas</h2><p className="mt-1 text-xs text-zolo-muted">Todas las pistas que marcaste con corazón</p></div>{loading?<div className="space-y-2">{Array.from({length:8}).map((_,i)=><Skeleton key={i} className="h-[68px]"/> )}</div>:<div className="overflow-hidden rounded-xl border border-white/6 bg-zolo-panel">{query?.map((track,index)=><div key={track.id} className="group grid h-[68px] grid-cols-[44px_minmax(0,1fr)_44px] items-center gap-3 border-b border-white/5 px-3 last:border-0 hover:bg-zolo-raised"><button onClick={()=>onPlay(query,index)} className="h-11 w-11"><Cover src={track.art_url} title={track.title} className="h-11 w-11"/></button><button onClick={()=>onPlay(query,index)} className="min-w-0 text-left"><p className="truncate text-sm font-semibold">{track.title}</p><p className="mt-1 truncate text-xs text-zolo-muted">{track.artist}</p></button><TrackMenu track={track} compact /></div>)}</div>}{!loading&&!query?.length&&<EmptyState icon="heart" title="Sin canciones favoritas" text="Marca canciones con corazón para verlas aquí." />}</section>
}

function EmptyState({ icon, title, text }: { icon:'queue'|'album'|'artist'|'heart'; title:string; text:string }) {
  return <div className="mt-4 rounded-2xl border border-dashed border-white/10 bg-zolo-panel/40 px-6 py-14 text-center"><div className="mx-auto flex h-12 w-12 items-center justify-center rounded-full bg-zolo-gold/10 text-zolo-gold"><Icon name={icon} size={22}/></div><h3 className="mt-4 text-base font-bold">{title}</h3><p className="mt-2 text-sm text-zolo-muted">{text}</p></div>
}
