import { useEffect, useRef, useState, type MouseEvent as ReactMouseEvent } from 'react'
import { createPortal } from 'react-dom'
import { api, type Track } from './api'
import { usePlayback } from './playback'
import { Icon } from './components'

export default function PlaylistMenu({
  playlistId,
  title,
  tracks,
  onEdit,
  onDelete,
  onShuffle,
}: {
  playlistId: string
  title: string
  tracks: Track[]
  onEdit: () => void
  onDelete: () => void
  onShuffle: () => void
}) {
  const { actions } = usePlayback()
  const [open, setOpen] = useState(false)
  const [position, setPosition] = useState({ top: 0, left: 0 })
  const [duplicating, setDuplicating] = useState(false)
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
      const top = rect.bottom + 8 + 230 > window.innerHeight ? Math.max(12, rect.top - 238) : rect.bottom + 8
      setPosition({ top, left })
    }
    setOpen((value) => !value)
  }

  async function duplicate() {
    if (!tracks.length) return
    setDuplicating(true)
    try {
      const playlist = await api.createPlaylist(`${title} (copia)`)
      for (const track of tracks) await api.addPlaylistItem(playlist.id, track.id)
      setOpen(false)
    } finally { setDuplicating(false) }
  }

  return <>
    <button ref={buttonRef} onClick={toggle} onMouseDown={(event)=>{event.stopPropagation();event.preventDefault()}} className="flex h-11 w-11 items-center justify-center rounded-full text-zolo-muted transition hover:bg-white/6 hover:text-white" aria-label="Más opciones de la lista"><Icon name="more" size={20}/></button>

    {open && createPortal(<div ref={menuRef} onMouseDown={(event)=>event.stopPropagation()} onClick={(event)=>event.stopPropagation()} style={{ position:'fixed', top:position.top, left:position.left, zIndex:80 }} className="w-[250px] overflow-hidden rounded-xl border border-white/10 bg-[#181818] p-1.5 shadow-[0_18px_50px_-20px_rgba(0,0,0,.95)]">
      <button onClick={(event)=>{event.stopPropagation();event.preventDefault();setOpen(false);onEdit()}} className="menu-row"><Icon name="more" size={17}/>Editar nombre y descripción</button>
      <button disabled={!tracks.length} onClick={(event)=>{event.stopPropagation();event.preventDefault();actions.enqueue(tracks);setOpen(false)}} className="menu-row"><Icon name="queue" size={17}/>Agregar toda la lista a la fila</button>
      <button disabled={!tracks.length} onClick={(event)=>{event.stopPropagation();event.preventDefault();onShuffle();setOpen(false)}} className="menu-row"><Icon name="shuffle" size={17}/>Reproducir aleatorio</button>
      <button disabled={!tracks.length||duplicating} onClick={(event)=>{event.stopPropagation();event.preventDefault();void duplicate()}} className="menu-row"><Icon name="queue" size={17}/>{duplicating?'Duplicando…':'Duplicar lista'}</button>
      <button onClick={(event)=>{event.stopPropagation();event.preventDefault();setOpen(false);onDelete()}} className="menu-row text-zolo-error hover:bg-zolo-error/10"><Icon name="trash" size={17}/>Eliminar lista</button>
    </div>, document.body)}
  </>
}
