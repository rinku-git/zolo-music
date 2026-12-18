import { useEffect, useRef, useState, type MouseEvent as ReactMouseEvent } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { createPortal } from 'react-dom'
import { useNavigate } from 'react-router-dom'
import { api, type Track } from './api'
import { usePlayback } from './playback'
import { Cover, Icon } from './components'

export default function TrackMenu({ track, compact = false }: { track: Track; compact?: boolean }) {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const { actions } = usePlayback()
  const [open, setOpen] = useState(false)
  const [favorite, setFavorite] = useState(false)
  const [albumsOpen, setAlbumsOpen] = useState(false)
  const [artistsOpen, setArtistsOpen] = useState(false)
  const [playlistsOpen, setPlaylistsOpen] = useState(false)
  const [busy, setBusy] = useState(false)
  const [position, setPosition] = useState({ top: 0, left: 0 })
  const buttonRef = useRef<HTMLButtonElement>(null)
  const menuRef = useRef<HTMLDivElement>(null)

  function stop(event: ReactMouseEvent) { event.stopPropagation(); event.preventDefault() }

  useEffect(() => {
    if (!open) return
    void api.favorites().then((result) => setFavorite(result.favorites.some((item) => item.id === track.id))).catch(() => {})
    const close = (event: MouseEvent) => { if (!menuRef.current?.contains(event.target as Node) && !buttonRef.current?.contains(event.target as Node)) setOpen(false) }
    const escape = (event: KeyboardEvent) => { if (event.key === 'Escape') setOpen(false) }
    document.addEventListener('mousedown', close)
    window.addEventListener('keydown', escape)
    return () => { document.removeEventListener('mousedown', close); window.removeEventListener('keydown', escape) }
  }, [open])

  function toggleMenu(event: ReactMouseEvent) {
    event.stopPropagation()
    event.preventDefault()
    if (!open && buttonRef.current) {
      const rect = buttonRef.current.getBoundingClientRect()
      const menuWidth = 250
      const estimatedHeight = 220
      const left = Math.max(12, Math.min(window.innerWidth - menuWidth - 12, rect.right - menuWidth))
      const below = rect.bottom + 8
      const top = below + estimatedHeight > window.innerHeight ? Math.max(12, rect.top - estimatedHeight - 8) : below
      setPosition({ top, left })
    }
    setOpen((value) => !value)
  }

  async function toggleFavorite(event: ReactMouseEvent) {
    event.stopPropagation(); event.preventDefault()
    setBusy(true)
    try {
      if (favorite) await api.removeFavorite(track.id)
      else await api.addFavorite(track.id)
      setFavorite(!favorite)
      await Promise.all([
        queryClient.invalidateQueries({ queryKey:['library-favorite-songs'] }),
        queryClient.invalidateQueries({ queryKey:['favorites'] }),
      ])
    } finally { setBusy(false); setOpen(false) }
  }

  function openAlbum(event: ReactMouseEvent) {
    event.stopPropagation(); event.preventDefault(); setOpen(false)
    if (track.release_id) {
      navigate(`/release/${track.release_id}`)
    } else {
      setAlbumsOpen(true)
    }
  }
  function openArtist(event: ReactMouseEvent) {
    event.stopPropagation(); event.preventDefault(); setOpen(false)
    setArtistsOpen(true)
  }

  return <>
    <button ref={buttonRef} onClick={toggleMenu} onMouseDown={stop} className={`${compact ? 'h-8 w-8' : 'h-9 w-9'} flex shrink-0 items-center justify-center rounded-full text-zolo-muted transition hover:bg-white/6 hover:text-white`} aria-label={`Opciones de ${track.title}`}><Icon name="more" size={18}/></button>

    {open && createPortal(<div ref={menuRef} onMouseDown={stop} onClick={stop} style={{ position:'fixed', top:position.top, left:position.left, zIndex:80 }} className="w-[250px] overflow-hidden rounded-xl border border-white/10 bg-[#181818] p-1.5 shadow-[0_18px_50px_-20px_rgba(0,0,0,.95)]">
      <button onClick={(event)=>{event.stopPropagation();event.preventDefault();actions.playNext([track]);setOpen(false)}} className="menu-row"><Icon name="next" size={17}/>Reproducir siguiente</button>
      <button onClick={(event)=>{event.stopPropagation();event.preventDefault();actions.enqueue([track]);setOpen(false)}} className="menu-row"><Icon name="queue" size={17}/>Agregar al final de la cola</button>
      <button disabled={busy} onClick={(event)=>void toggleFavorite(event)} className="menu-row"><Icon name="heart" size={17}/>{favorite ? 'Quitar de favoritos' : 'Agregar a favoritos'}</button>
      <button onClick={(event)=>{event.stopPropagation();event.preventDefault();setOpen(false);setPlaylistsOpen(true)}} className="menu-row"><Icon name="queue" size={17}/>Agregar a una lista</button>
      <button onClick={(event)=>openAlbum(event)} className="menu-row"><Icon name="album" size={17}/>Ver álbum</button>
      <button onClick={(event)=>openArtist(event)} className="menu-row"><Icon name="artist" size={17}/>Ver artista</button>
    </div>, document.body)}

    {playlistsOpen && <PlaylistPicker track={track} onClose={() => setPlaylistsOpen(false)} />}
    {albumsOpen && <TrackAlbums track={track} onClose={() => setAlbumsOpen(false)} />}
    {artistsOpen && <TrackArtists track={track} onClose={() => setArtistsOpen(false)} />}
  </>
}

function PlaylistPicker({ track, onClose }: { track: Track; onClose: () => void }) {
  const [data, setData] = useState<{ playlists: { id:string; title:string }[] } | null>(null)
  const [loading, setLoading] = useState(true)
  const [name, setName] = useState('')
  const [busy, setBusy] = useState(false)
  useEffect(() => { void api.playlists().then(setData).finally(()=>setLoading(false)) }, [])
  async function add(playlistId: string) { setBusy(true); try { await api.addPlaylistItem(playlistId, track.id); onClose() } finally { setBusy(false) } }
  async function createAndAdd() { if (!name.trim()) return; setBusy(true); try { const playlist=await api.createPlaylist(name.trim()); await api.addPlaylistItem(playlist.id, track.id); onClose() } finally { setBusy(false) } }
  return <Modal title="Agregar a una lista" onClose={onClose}><p className="mb-3 truncate text-sm text-zolo-muted">{track.title}</p>{loading ? <p className="py-8 text-center text-sm text-zolo-muted">Cargando listas…</p> : <div className="max-h-72 space-y-1 overflow-y-auto">{data?.playlists.map((playlist)=><button key={playlist.id} disabled={busy} onClick={()=>void add(playlist.id)} className="flex h-12 w-full items-center rounded-lg px-3 text-left text-sm font-semibold hover:bg-zolo-raised">{playlist.title}</button>)}</div>}<div className="mt-4 flex gap-2"><input value={name} onChange={(e)=>setName(e.target.value)} placeholder="Nueva lista" className="h-11 min-w-0 flex-1 rounded-lg border border-white/10 bg-zolo-black px-3 text-sm outline-none focus:border-zolo-gold/60"/><button disabled={busy || !name.trim()} onClick={()=>void createAndAdd()} className="h-11 rounded-lg bg-zolo-gold px-4 text-sm font-bold text-black disabled:opacity-40">Crear</button></div></Modal>
}

function TrackAlbums({ track, onClose }: { track: Track; onClose: () => void }) {
  const navigate = useNavigate()
  const [detail, setDetail] = useState<Awaited<ReturnType<typeof api.recording>> | null>(null)
  useEffect(() => {
    void api.recording(track.id).then((value) => {
      setDetail(value)
      if (value.appearances.length === 1) {
        onClose()
        navigate(`/release/${value.appearances[0].release_id}`)
      }
    })
  }, [track.id])
  return <Modal title="Álbumes" onClose={onClose}><div className="max-h-72 overflow-y-auto">{detail ? detail.appearances.length > 1 ? detail.appearances.map((appearance)=><button key={appearance.release_id} onClick={()=>{onClose();navigate(`/release/${appearance.release_id}`)}} className="flex h-12 w-full items-center rounded-lg px-3 text-left text-sm font-semibold hover:bg-zolo-raised">{appearance.title}</button>) : null : <p className="py-8 text-center text-sm text-zolo-muted">Cargando…</p>}</div></Modal>
}

function TrackArtists({ track, onClose }: { track: Track; onClose: () => void }) {
  const navigate = useNavigate()
  const [detail, setDetail] = useState<Awaited<ReturnType<typeof api.recording>> | null>(null)
  const [artistDetails, setArtistDetails] = useState<Record<string, Awaited<ReturnType<typeof api.artist>>>>({})
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    let active = true
    void api.recording(track.id).then(async (value) => {
      if (!active) return
      setDetail(value)
      if (value.artists.length === 1) {
        onClose()
        navigate(`/artist/${value.artists[0].id}`)
        return
      }
      const entries = await Promise.all(value.artists.map(async (artist) => {
        try { return [artist.id, await api.artist(artist.id)] as const } catch { return [artist.id, null] as const }
      }))
      if (!active) return
      setArtistDetails(Object.fromEntries(entries.filter((entry): entry is readonly [string, Awaited<ReturnType<typeof api.artist>>] => entry[1] !== null)))
      setLoading(false)
    }).catch(() => setLoading(false))
    return () => { active = false }
  }, [track.id])

  return <Modal title="Artistas" onClose={onClose} wide>
    <div className="max-h-[420px] overflow-y-auto pr-1">
      {loading ? <div className="space-y-2">{[1,2,3].map((item)=><div key={item} className="flex h-20 items-center gap-4 rounded-xl bg-zolo-raised px-3"><div className="h-14 w-14 animate-pulse rounded-full bg-zolo-soft"/><div className="h-4 w-40 animate-pulse rounded bg-zolo-soft"/></div>)}</div> :
        detail?.artists.length ? <div className="space-y-2">{detail.artists.map((artist) => {
          const full = artistDetails[artist.id]
          return <button key={artist.id} onClick={()=>{onClose();navigate(`/artist/${artist.id}`)}} className="group flex h-[76px] w-full items-center gap-4 rounded-xl border border-white/6 bg-zolo-panel px-3 text-left transition hover:-translate-y-px hover:border-zolo-gold/25 hover:bg-zolo-raised">
            <Cover src={full?.art_url_full ?? full?.art_url} title={artist.name} round className="h-14 w-14 shrink-0 shadow-[0_10px_24px_-16px_rgba(0,0,0,.95)]" />
            <span className="min-w-0 flex-1"><span className="block truncate text-base font-bold">{artist.name}</span><span className="mt-1 block text-xs font-medium uppercase tracking-[.14em] text-zolo-gold/70">Artista</span></span>
            <span className="flex h-9 w-9 items-center justify-center rounded-full text-zolo-dim transition group-hover:bg-zolo-gold group-hover:text-black"><Icon name="chevron" size={16}/></span>
          </button>
        })}</div> : <p className="py-10 text-center text-sm text-zolo-muted">No hay artistas asociados</p>}
    </div>
  </Modal>
}

function Modal({ title, onClose, children, wide = false }: { title:string; onClose:()=>void; children:React.ReactNode; wide?: boolean }) {
  return <div className="fixed inset-0 z-[90] flex items-center justify-center px-4"><button className="absolute inset-0 bg-black/75 backdrop-blur-md" onClick={onClose} aria-label="Cerrar"/><div className={`relative w-full ${wide ? 'max-w-md' : 'max-w-sm'} overflow-hidden rounded-2xl border border-zolo-gold/15 bg-[linear-gradient(145deg,#1d1b12,#181818_38%,#151515)] p-5 shadow-[0_28px_90px_-30px_rgba(0,0,0,.98)]`}><div className="mb-5 flex items-center justify-between"><div><p className="mb-1 text-[10px] font-bold uppercase tracking-[.18em] text-zolo-gold">Zolo</p><h2 className="text-xl font-black">{title}</h2></div><button onClick={onClose} className="flex h-9 w-9 items-center justify-center rounded-full border border-white/8 text-zolo-muted hover:bg-white/6 hover:text-white">×</button></div>{children}</div></div>
}
