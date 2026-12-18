import { useEffect, useRef, useState, type MouseEvent as ReactMouseEvent } from 'react'
import { createPortal } from 'react-dom'
import { useNavigate } from 'react-router-dom'
import { api, type Playlist, type Track } from './api'
import { usePlayback } from './playback'
import { Icon } from './components'

export default function AlbumMenu({
  tracks,
  favorited,
  artistId,
  artistName,
  title,
  onToggleFavorite,
  onShuffle,
}: {
  tracks: Track[]
  favorited: boolean
  artistId?: string
  artistName?: string
  title: string
  onToggleFavorite: () => void
  onShuffle: () => void
}) {
  const navigate = useNavigate()
  const { actions } = usePlayback()
  const [open, setOpen] = useState(false)
  const [position, setPosition] = useState({ top: 0, left: 0 })
  const [playlistsOpen, setPlaylistsOpen] = useState(false)
  const buttonRef = useRef<HTMLButtonElement>(null)
  const menuRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!open) return
    const close = (event: MouseEvent) => { if (!menuRef.current?.contains(event.target as Node) && !buttonRef.current?.contains(event.target as Node)) setOpen(false) }
    const escape = (event: KeyboardEvent) => { if (event.key === 'Escape') setOpen(false) }
    document.addEventListener('mousedown', close)
    window.addEventListener('keydown', escape)
    return () => { document.removeEventListener('mousedown', close); window.removeEventListener('keydown', escape) }
  }, [open])

  function toggle(event: ReactMouseEvent) {
    event.stopPropagation(); event.preventDefault()
    if (!open && buttonRef.current) {
      const rect = buttonRef.current.getBoundingClientRect()
      const menuWidth = 250
      const left = Math.max(12, Math.min(window.innerWidth - menuWidth - 12, rect.right - menuWidth))
      const top = rect.bottom + 8 + 220 > window.innerHeight ? Math.max(12, rect.top - 228) : rect.bottom + 8
      setPosition({ top, left })
    }
    setOpen((value) => !value)
  }

  return <>
    <button ref={buttonRef} onClick={toggle} onMouseDown={(event)=>{event.stopPropagation();event.preventDefault()}} className="flex h-11 w-11 items-center justify-center rounded-full text-zolo-muted transition hover:bg-white/6 hover:text-white" aria-label="Más opciones del álbum"><Icon name="more" size={20}/></button>

    {open && createPortal(<div ref={menuRef} onMouseDown={(event)=>event.stopPropagation()} onClick={(event)=>event.stopPropagation()} style={{ position:'fixed', top:position.top, left:position.left, zIndex:80 }} className="w-[250px] overflow-hidden rounded-xl border border-white/10 bg-[#181818] p-1.5 shadow-[0_18px_50px_-20px_rgba(0,0,0,.95)]">
      <button disabled={!tracks.length} onClick={(event)=>{event.stopPropagation();event.preventDefault();actions.enqueue(tracks);setOpen(false)}} className="menu-row"><Icon name="queue" size={17}/>Agregar a la fila</button>
      <button disabled={!tracks.length} onClick={(event)=>{event.stopPropagation();event.preventDefault();setOpen(false);setPlaylistsOpen(true)}} className="menu-row"><Icon name="queue" size={17}/>Agregar a una lista</button>
      <button onClick={(event)=>{event.stopPropagation();event.preventDefault();onShuffle();setOpen(false)}} className="menu-row"><Icon name="shuffle" size={17}/>Reproducir aleatorio</button>
      <button onClick={(event)=>{event.stopPropagation();event.preventDefault();onToggleFavorite();setOpen(false)}} className="menu-row"><Icon name="heart" size={17}/>{favorited ? 'Quitar de favoritos' : 'Agregar a favoritos'}</button>
      {artistId && <button onClick={(event)=>{event.stopPropagation();event.preventDefault();setOpen(false);navigate(`/artist/${artistId}`)}} className="menu-row"><Icon name="artist" size={17}/>Ir al artista{artistName ? ` · ${artistName}` : ''}</button>}
    </div>, document.body)}

    {playlistsOpen && <AlbumPlaylistPicker tracks={tracks} title={title} onClose={() => setPlaylistsOpen(false)} />}
  </>
}

function AlbumPlaylistPicker({ tracks, title, onClose }: { tracks: Track[]; title: string; onClose: () => void }) {
  const [data, setData] = useState<{ playlists: Playlist[] } | null>(null)
  const [loading, setLoading] = useState(true)
  const [name, setName] = useState('')
  const [busy, setBusy] = useState(false)
  useEffect(() => { void api.playlists().then(setData).finally(()=>setLoading(false)) }, [])

  async function add(playlistId: string) {
    setBusy(true)
    try { for (const track of tracks) await api.addPlaylistItem(playlistId, track.id); onClose() } finally { setBusy(false) }
  }
  async function createAndAdd() {
    if (!name.trim()) return
    setBusy(true)
    try { const playlist = await api.createPlaylist(name.trim()); for (const track of tracks) await api.addPlaylistItem(playlist.id, track.id); onClose() } finally { setBusy(false) }
  }

  return <div className="fixed inset-0 z-[90] flex items-center justify-center px-4"><button className="absolute inset-0 bg-black/75 backdrop-blur-md" onClick={onClose}/><div className="relative w-full max-w-sm overflow-hidden rounded-2xl border border-zolo-gold/15 bg-[linear-gradient(145deg,#1d1b12,#181818_38%,#151515)] p-5 shadow-2xl"><div className="mb-5 flex items-center justify-between"><div><p className="mb-1 text-[10px] font-bold uppercase tracking-[.18em] text-zolo-gold">Álbum</p><h2 className="max-w-[260px] truncate text-xl font-black">Agregar {title}</h2></div><button onClick={onClose} className="flex h-9 w-9 items-center justify-center rounded-full border border-white/8 text-zolo-muted hover:text-white">×</button></div>{loading ? <p className="py-8 text-center text-sm text-zolo-muted">Cargando listas…</p> : <div className="max-h-72 space-y-1 overflow-y-auto">{data?.playlists.map((playlist)=><button key={playlist.id} disabled={busy} onClick={()=>void add(playlist.id)} className="flex h-12 w-full items-center rounded-lg px-3 text-left text-sm font-semibold hover:bg-zolo-raised">{playlist.title}</button>)}</div>}<div className="mt-4 flex gap-2"><input value={name} onChange={(e)=>setName(e.target.value)} placeholder="Nueva lista" className="h-11 min-w-0 flex-1 rounded-lg border border-white/10 bg-zolo-black px-3 text-sm outline-none focus:border-zolo-gold/60"/><button disabled={busy || !name.trim()} onClick={()=>void createAndAdd()} className="h-11 rounded-lg bg-zolo-gold px-4 text-sm font-bold text-black disabled:opacity-40">Crear</button></div></div></div>
}
