import { usePlayback } from './playback'
import { Cover, Icon } from './components'

export default function QueuePanel({ open, onClose }: { open: boolean; onClose: () => void }) {
  const { state, actions } = usePlayback()
  const current = state.queue[state.index]

  if (!open) return null

  return <div className="fixed inset-0 z-50" role="dialog" aria-modal="true" aria-label="Cola de reproducción">
    <button className="absolute inset-0 bg-black/55 backdrop-blur-[2px]" onClick={onClose} aria-label="Cerrar cola" />
    <aside className="absolute bottom-0 right-0 top-0 flex w-full max-w-[420px] flex-col border-l border-white/8 bg-[#101010] shadow-[-24px_0_70px_-35px_rgba(0,0,0,.95)]">
      <header className="flex h-[72px] items-center justify-between border-b border-white/8 px-5">
        <div><h2 className="text-lg font-black">Cola de reproducción</h2>{state.sourceLabel && <p className="mt-1 max-w-[280px] truncate text-xs text-zolo-muted">{state.sourceLabel}</p>}</div>
        <button onClick={onClose} className="flex h-9 w-9 items-center justify-center rounded-full text-zolo-muted hover:bg-white/6 hover:text-white" aria-label="Cerrar"><span className="text-2xl leading-none">×</span></button>
      </header>

      <div className="flex-1 overflow-y-auto px-4 py-5">
        {current ? <section>
          <div className="mb-3 flex items-center justify-between"><h3 className="text-xs font-bold uppercase tracking-[.16em] text-zolo-gold">En reproducción</h3>{state.shuffle && <span className="flex items-center gap-1 text-[10px] font-bold uppercase tracking-wider text-zolo-gold"><Icon name="shuffle" size={12}/>Aleatorio</span>}</div>
          <button onClick={() => actions.playAt(state.index)} className="mb-7 flex w-full items-center gap-3 rounded-xl border border-zolo-gold/20 bg-zolo-gold/8 p-3 text-left">
            <Cover src={current.art_url} title={current.title} className="h-14 w-14 shrink-0" />
            <span className="min-w-0 flex-1"><span className="block truncate text-sm font-bold text-zolo-gold">{current.title}</span><span className="mt-1 block truncate text-xs text-zolo-muted">{current.artist}</span></span>
            <Icon name={state.playing ? 'pause' : 'play'} size={18}/>
          </button>
        </section> : <p className="py-16 text-center text-sm text-zolo-muted">La cola está vacía</p>}

        {state.queue.length > 0 && <>
          {state.queue.slice(0, state.index).length > 0 && <section className="mb-7">
            <div className="mb-3"><h3 className="text-xs font-bold uppercase tracking-[.16em] text-zolo-muted">Anteriores</h3></div>
            <div className="overflow-hidden rounded-xl border border-white/6 bg-zolo-panel">
              {state.queue.slice(0, state.index).map((track, index) => <div key={`${track.id}-${index}`} className="group grid h-[68px] grid-cols-[44px_minmax(0,1fr)_38px] items-center gap-3 border-b border-white/5 px-3 last:border-0 hover:bg-zolo-raised">
                <button onClick={() => actions.playAt(index)} className="h-11 w-11"><Cover src={track.art_url} title={track.title} className="h-11 w-11" /></button>
                <button onClick={() => actions.playAt(index)} className="min-w-0 text-left"><span className="block truncate text-sm font-semibold">{track.title}</span><span className="mt-1 block truncate text-xs text-zolo-muted">{track.artist}</span></button>
                <button onClick={() => actions.removeAt(index)} className="flex h-9 w-9 items-center justify-center rounded-full text-zolo-dim opacity-70 hover:bg-white/6 hover:text-zolo-error sm:opacity-0 sm:group-hover:opacity-100" aria-label={`Quitar ${track.title}`}><Icon name="trash" size={16}/></button>
              </div>)}
            </div>
          </section>}

          <section>
            <div className="mb-3 flex items-center justify-between"><h3 className="text-xs font-bold uppercase tracking-[.16em] text-zolo-muted">Siguiente</h3><button onClick={() => actions.clear()} className="text-xs font-bold text-zolo-muted hover:text-zolo-error">Vaciar cola</button></div>
            <div className="overflow-hidden rounded-xl border border-white/6 bg-zolo-panel">
              {state.queue.slice(state.index + 1).map((track, offset) => {
                const index = state.index + 1 + offset
                return <div key={`${track.id}-${index}`} className="group grid h-[68px] grid-cols-[44px_minmax(0,1fr)_38px] items-center gap-3 border-b border-white/5 px-3 last:border-0 hover:bg-zolo-raised">
                  <button onClick={() => actions.playAt(index)} className="h-11 w-11"><Cover src={track.art_url} title={track.title} className="h-11 w-11" /></button>
                  <button onClick={() => actions.playAt(index)} className="min-w-0 text-left"><span className="block truncate text-sm font-semibold">{track.title}</span><span className="mt-1 block truncate text-xs text-zolo-muted">{track.artist}</span></button>
                  <button onClick={() => actions.removeAt(index)} className="flex h-9 w-9 items-center justify-center rounded-full text-zolo-dim opacity-70 hover:bg-white/6 hover:text-zolo-error sm:opacity-0 sm:group-hover:opacity-100" aria-label={`Quitar ${track.title}`}><Icon name="trash" size={16}/></button>
                </div>
              })}
              {state.index >= state.queue.length - 1 && <p className="py-10 text-center text-xs text-zolo-muted">No hay pistas siguientes</p>}
            </div>
          </section>
        </>}
      </div>
    </aside>
  </div>
}
