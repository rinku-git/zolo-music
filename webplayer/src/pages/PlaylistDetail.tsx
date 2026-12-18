import { useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate, useParams } from 'react-router-dom'
import { api, type Track } from '../api'
import { Cover, Icon, Skeleton } from '../components'
import TrackMenu from '../TrackMenu'
import { usePlayback } from '../playback'
import PlaylistMenu from '../PlaylistMenu'

export default function PlaylistDetail({ onPlay }: { onPlay: (tracks: Track[], index?: number) => void }) {
  const { id = '' } = useParams()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const { actions } = usePlayback()
  const [editing, setEditing] = useState(false)
  const [title, setTitle] = useState('')
  const [description, setDescription] = useState('')
  const [busy, setBusy] = useState(false)
  const [confirmDelete, setConfirmDelete] = useState(false)

  const query = useQuery({ queryKey:['playlist',id], queryFn:()=>api.playlist(id), enabled:Boolean(id) })
  const playlist = query.data

  function startEdit() { if (!playlist) return; setTitle(playlist.title); setDescription(playlist.description ?? ''); setEditing(true) }
  async function saveEdit() {
    if (!playlist || !title.trim()) return
    setBusy(true)
    try { await api.updatePlaylist(id,{title:title.trim(),description:description.trim()}); await queryClient.invalidateQueries({queryKey:['playlist',id]}); await queryClient.invalidateQueries({queryKey:['library-playlists']}); setEditing(false) } finally { setBusy(false) }
  }
  async function deletePlaylist() { setBusy(true); try { await api.deletePlaylist(id); await queryClient.invalidateQueries({queryKey:['library-playlists']}); navigate('/library?tab=playlists') } finally { setBusy(false); setConfirmDelete(false) } }
  async function removeItem(itemId: string) { await api.removePlaylistItem(id,itemId); await queryClient.invalidateQueries({queryKey:['playlist',id]}); await queryClient.invalidateQueries({queryKey:['library-playlists']}) }

  if (query.isLoading) return <div className="mx-auto max-w-[1500px]"><Skeleton className="h-72 w-full"/><div className="mt-6 space-y-2">{[1,2,3,4].map((item)=><Skeleton key={item} className="h-[68px]"/> )}</div></div>
  if (!playlist) return <div className="py-20 text-center text-zolo-muted">No se pudo cargar esta lista.</div>

  const tracks: Track[] = playlist.items.filter((item)=>item.has_file).map((item)=>({id:item.recording_id,title:item.title,artist:item.artists?.join(', ') || 'Zolo',artists:item.artists,duration_ms:item.duration_ms,art_url:item.art_url}))

  return <div className="mx-auto max-w-[1500px]">
    <section className="-mx-4 -mt-5 flex flex-col items-center border-b border-white/6 bg-[radial-gradient(circle_at_25%_20%,rgba(255,215,0,.12),transparent_35%),linear-gradient(180deg,#1a1a1a,#090909)] px-4 pb-8 pt-7 text-center sm:-mx-6 sm:-mt-7 sm:flex-row sm:items-end sm:px-7 sm:text-left lg:-mx-8 lg:px-8">
      <Cover src={playlist.art_url} title={playlist.title} className="h-52 w-52 shrink-0 shadow-[0_24px_60px_-30px_rgba(0,0,0,.95)] sm:h-64 sm:w-64" />
      <div className="mt-5 min-w-0 sm:ml-6 sm:mt-0"><p className="text-xs font-bold uppercase tracking-[.18em] text-zolo-gold">Lista</p><h1 className="mt-2 truncate text-3xl font-black sm:text-5xl lg:text-6xl">{playlist.title}</h1>{playlist.description && <p className="mt-3 max-w-xl text-sm text-zolo-muted">{playlist.description}</p>}<p className="mt-3 text-sm text-zolo-muted">{playlist.item_count} pistas</p></div>
    </section>

    <section className="flex items-center gap-3 py-5">
      <button disabled={!tracks.length} onClick={()=>onPlay(tracks,0)} className="flex h-12 w-12 items-center justify-center rounded-full bg-zolo-gold text-black shadow-[0_10px_30px_-12px_rgba(255,215,0,.8)] transition hover:scale-105 disabled:opacity-40" aria-label="Reproducir lista"><Icon name="play" size={20}/></button>
      <button disabled={!tracks.length} onClick={()=>actions.playCollection(tracks,`Lista · ${playlist.title}`,playlist.title,Math.floor(Math.random()*tracks.length),true)} className="flex h-11 w-11 items-center justify-center rounded-full border border-white/15 text-zolo-muted transition hover:border-zolo-gold hover:text-zolo-gold disabled:opacity-40" aria-label="Aleatorio"><Icon name="shuffle" size={18}/></button>
      <PlaylistMenu
        playlistId={id}
        title={playlist.title}
        tracks={tracks}
        onEdit={startEdit}
        onDelete={()=>setConfirmDelete(true)}
        onShuffle={()=>actions.playCollection(tracks,`Lista · ${playlist.title}`,playlist.title,Math.floor(Math.random()*tracks.length),true)}
      />
    </section>

    <section className="overflow-hidden rounded-xl border border-white/6 bg-zolo-panel">
      {playlist.items.length===0 && <p className="py-14 text-center text-sm text-zolo-muted">Esta lista todavía no tiene pistas.</p>}
      {playlist.items.map((item,index)=><div key={item.id} className="group grid h-[68px] grid-cols-[36px_44px_minmax(0,1fr)_44px] items-center gap-3 border-b border-white/5 px-3 last:border-0 hover:bg-zolo-raised sm:grid-cols-[36px_44px_minmax(0,1fr)_80px_44px]">
        <button disabled={!item.has_file} onClick={()=>onPlay(tracks,tracks.findIndex((track)=>track.id===item.recording_id))} className="text-center text-sm text-zolo-muted group-hover:text-zolo-gold disabled:opacity-45"><span className="group-hover:hidden">{index+1}</span><span className="hidden group-hover:inline"><Icon name="play" size={15}/></span></button>
        <button disabled={!item.has_file} onClick={()=>onPlay(tracks,tracks.findIndex((track)=>track.id===item.recording_id))} className="h-11 w-11"><Cover src={item.art_url} title={item.title} className="h-11 w-11"/></button>
        <button disabled={!item.has_file} onClick={()=>onPlay(tracks,tracks.findIndex((track)=>track.id===item.recording_id))} className="min-w-0 text-left"><span className="block truncate text-sm font-semibold">{item.title}</span><span className="mt-1 block truncate text-xs text-zolo-muted">{item.artists?.join(', ') || 'Zolo'}</span></button>
        <span className="hidden text-right text-xs text-zolo-muted sm:block">{item.duration_ms ? `${Math.floor(item.duration_ms/60000)}:${String(Math.floor(item.duration_ms/1000)%60).padStart(2,'0')}`:'—'}</span>
        <div className="flex items-center justify-end gap-1"><button onClick={()=>void removeItem(item.id)} className="flex h-8 w-8 items-center justify-center rounded-full text-zolo-dim hover:bg-zolo-error/10 hover:text-zolo-error" aria-label={`Quitar ${item.title} de la lista`}><Icon name="trash" size={16}/></button><TrackMenu track={{id:item.recording_id,title:item.title,artist:item.artists?.join(', ')||'Zolo',artists:item.artists,duration_ms:item.duration_ms,art_url:item.art_url}} compact /></div>
      </div>)}
    </section>

    {editing && <Modal title="Editar lista" onClose={()=>setEditing(false)}><label className="block"><span className="mb-2 block text-xs font-bold uppercase tracking-wider text-zolo-muted">Nombre</span><input value={title} onChange={(e)=>setTitle(e.target.value)} maxLength={120} className="h-11 w-full rounded-lg border border-white/10 bg-zolo-black px-3 text-sm outline-none focus:border-zolo-gold/60"/></label><label className="mt-4 block"><span className="mb-2 block text-xs font-bold uppercase tracking-wider text-zolo-muted">Descripción</span><textarea value={description} onChange={(e)=>setDescription(e.target.value)} maxLength={500} rows={4} className="w-full resize-none rounded-lg border border-white/10 bg-zolo-black px-3 py-3 text-sm outline-none focus:border-zolo-gold/60"/></label><div className="mt-5 flex justify-end gap-2"><button onClick={()=>setEditing(false)} className="h-10 rounded-lg px-4 text-sm text-zolo-muted">Cancelar</button><button disabled={busy||!title.trim()} onClick={()=>void saveEdit()} className="h-10 rounded-lg bg-zolo-gold px-5 text-sm font-black text-black disabled:opacity-40">Guardar</button></div></Modal>}

    {confirmDelete && <Modal title="Eliminar lista" onClose={()=>setConfirmDelete(false)}><p className="text-sm text-zolo-muted">Se eliminará “{playlist.title}” y sus pistas de la lista. Esta acción no puede deshacerse.</p><div className="mt-5 flex justify-end gap-2"><button onClick={()=>setConfirmDelete(false)} className="h-10 rounded-lg px-4 text-sm text-zolo-muted">Cancelar</button><button disabled={busy} onClick={()=>void deletePlaylist()} className="h-10 rounded-lg bg-zolo-error px-5 text-sm font-black text-black disabled:opacity-40">Eliminar</button></div></Modal>}
  </div>
}

function Modal({title,onClose,children}:{title:string;onClose:()=>void;children:React.ReactNode}) {
  return <div className="fixed inset-0 z-[90] flex items-center justify-center px-4"><button className="absolute inset-0 bg-black/75 backdrop-blur-md" onClick={onClose}/><div className="relative w-full max-w-sm overflow-hidden rounded-2xl border border-zolo-gold/15 bg-[linear-gradient(145deg,#1d1b12,#181818_38%,#151515)] p-5 shadow-2xl"><div className="mb-5 flex items-center justify-between"><h2 className="text-xl font-black">{title}</h2><button onClick={onClose} className="flex h-9 w-9 items-center justify-center rounded-full border border-white/8 text-zolo-muted hover:text-white">×</button></div>{children}</div></div>
}
