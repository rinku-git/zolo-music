import { useEffect, useRef, useState } from 'react'
import { api, type Track } from './api'
import { Cover, Icon } from './components'

export interface PlayerProps { queue: Track[]; index: number; setIndex: (index: number) => void }

export default function Player({ queue, index, setIndex }: PlayerProps) {
  const audio = useRef<HTMLAudioElement>(null)
  const [playing, setPlaying] = useState(false); const [progress, setProgress] = useState(0); const [duration, setDuration] = useState(0); const [volume, setVolume] = useState(.8)
  const track = queue[index]

  useEffect(() => { if (!track) return; let cancelled = false; setPlaying(false); setProgress(0); api.playback(track.id).then(({url}) => { if (cancelled || !audio.current) return; audio.current.src = url; audio.current.volume = volume; void audio.current.play().then(()=>setPlaying(true)).catch(()=>setPlaying(false)) }); return () => { cancelled=true } }, [track?.id])
  useEffect(() => { if (audio.current) audio.current.volume = volume }, [volume])

  function toggle() { const element=audio.current; if (!element) return; if (element.paused) void element.play().then(()=>setPlaying(true)); else { element.pause(); setPlaying(false) } }
  function next() { if (queue.length) setIndex((index + 1) % queue.length) }
  function previous() { if (queue.length) setIndex((index - 1 + queue.length) % queue.length) }
  function seek(value: number) { if (audio.current) audio.current.currentTime=value; setProgress(value) }

  if (!track) return null
  const format=(seconds:number)=>`${Math.floor(seconds/60)}:${String(Math.floor(seconds%60)).padStart(2,'0')}`
  return <footer className="fixed bottom-0 left-0 right-0 z-40 h-[86px] border-t border-white/8 bg-[#101010]/98 px-3 backdrop-blur-xl md:left-[236px] md:px-5">
    <audio ref={audio} onTimeUpdate={(event)=>setProgress(event.currentTarget.currentTime)} onLoadedMetadata={(event)=>setDuration(event.currentTarget.duration||0)} onEnded={next} />
    <div className="mx-auto grid h-full max-w-[1500px] grid-cols-[minmax(150px,1fr)_minmax(180px,1.4fr)_minmax(120px,1fr)] items-center gap-3">
      <div className="flex min-w-0 items-center gap-3"><Cover src={track.art_url} title={track.title} className="h-12 w-12 shrink-0"/><div className="min-w-0"><p className="truncate text-sm font-bold">{track.title}</p><p className="mt-1 truncate text-xs text-zolo-muted">{track.artist}</p></div><button className="ml-1 hidden text-zolo-gold sm:block" aria-label="Favorito"><Icon name="heart" size={17}/></button></div>
      <div className="flex flex-col items-center"><div className="flex h-8 items-center gap-3"><button className="hidden text-zolo-muted sm:block"><Icon name="shuffle" size={17}/></button><button onClick={previous} className="text-zolo-muted hover:text-white"><Icon name="prev" size={18}/></button><button onClick={toggle} className="flex h-9 w-9 items-center justify-center rounded-full bg-white text-black hover:scale-[1.04]" aria-label={playing?'Pausar':'Reproducir'}><Icon name={playing?'pause':'play'} size={18}/></button><button onClick={next} className="text-zolo-muted hover:text-white"><Icon name="next" size={18}/></button><button className="hidden text-zolo-muted sm:block"><Icon name="repeat" size={17}/></button></div><div className="mt-1 flex w-full items-center gap-2"><span className="hidden w-8 text-right text-[10px] text-zolo-dim sm:block">{format(progress)}</span><input className="range h-1 min-w-0 flex-1" type="range" min="0" max={duration||0} step="0.1" value={progress} onChange={(e)=>seek(Number(e.target.value))}/><span className="hidden w-8 text-[10px] text-zolo-dim sm:block">{format(duration)}</span></div></div>
      <div className="flex items-center justify-end gap-3"><button className="hidden text-zolo-muted md:block"><Icon name="queue" size={18}/></button><Icon name="volume" size={18}/><input className="range hidden w-24 md:block" type="range" min="0" max="1" step="0.01" value={volume} onChange={(e)=>setVolume(Number(e.target.value))}/></div>
    </div>
  </footer>
}
