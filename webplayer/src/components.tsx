import { useState, type ReactNode } from 'react'
import { normalizeMediaUrl } from './api'

export function Icon({ name, size = 20 }: { name: 'home'|'search'|'library'|'heart'|'play'|'pause'|'next'|'prev'|'shuffle'|'repeat'|'volume'|'queue'|'more'|'chevron'|'album'|'artist'|'trash'|'logout'; size?: number }) {
  const paths: Record<string, ReactNode> = {
    home: <><path d="M3 11.5 12 4l9 7.5"/><path d="M5.5 10.5V21h13V10.5M9 21v-6h6v6"/></>,
    search: <><circle cx="10.5" cy="10.5" r="6.5"/><path d="m15.5 15.5 5 5"/></>,
    library: <><path d="M4 4v16M8 4v16M12 4v16M16 5l4-1v16l-4 1z"/></>,
    heart: <path d="M20.8 4.6a5.5 5.5 0 0 0-7.8 0L12 5.7l-1.1-1.1a5.5 5.5 0 0 0-7.8 7.8l1.1 1.1L12 21l7.8-7.5 1.1-1.1a5.5 5.5 0 0 0-.1-7.8Z"/>,
    play: <path d="m8 5 11 7-11 7Z" fill="currentColor"/>, pause: <><path d="M7 5h4v14H7zM13 5h4v14h-4z" fill="currentColor"/></>,
    next: <><path d="m5 5 10 7-10 7Z" fill="currentColor"/><path d="M18 5v14"/></>, prev: <><path d="m19 5-10 7 10 7Z" fill="currentColor"/><path d="M6 5v14"/></>,
    shuffle: <><path d="M3 7h3c4 0 5 10 9 10h6"/><path d="m18 14 3 3-3 3M3 17h3c1.5 0 2.5-1.5 3.5-3M15 7h6M18 4l3 3-3 3"/></>,
    repeat: <><path d="M17 2l4 4-4 4M3 11V9a3 3 0 0 1 3-3h15M7 22l-4-4 4-4M21 13v2a3 3 0 0 1-3 3H3"/></>,
    volume: <><path d="M11 5 6 9H2v6h4l5 4Z"/><path d="M15 9c1 1 1.5 2 1.5 3S16 14 15 15M18 6c2 2 3 4 3 6s-1 4-3 6"/></>,
    queue: <><path d="M4 6h16M4 12h10M4 18h7"/><path d="m17 16 4 3-4 3Z" fill="currentColor"/></>,
    more: <><circle cx="5" cy="12" r="1.5" fill="currentColor"/><circle cx="12" cy="12" r="1.5" fill="currentColor"/><circle cx="19" cy="12" r="1.5" fill="currentColor"/></>,
    chevron: <path d="m9 18 6-6-6-6"/>,
    album: <><rect x="3.5" y="3.5" width="17" height="17" rx="2"/><circle cx="12" cy="12" r="4"/><circle cx="12" cy="12" r="1" fill="currentColor"/></>,
    artist: <><circle cx="12" cy="8" r="3.5"/><path d="M5 21c.5-4 3-6.5 7-6.5s6.5 2.5 7 6.5"/></>,
    trash: <><path d="M4 7h16M9 7V4h6v3M7 7l1 13h8l1-13M10 11v5M14 11v5"/></>,
    logout: <><path d="M10 4H4v16h6M14 8l4 4-4 4M8 12h10"/></>,
  }
  return <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">{paths[name]}</svg>
}

export function Cover({ src, title, className = '', round = false }: { src?: string; title: string; className?: string; round?: boolean }) {
  const [failed, setFailed] = useState(false)
  const url = normalizeMediaUrl(src)
  return <div className={`relative overflow-hidden bg-zolo-raised ${round ? 'rounded-full' : 'rounded-lg'} ${className}`}>
    {url && !failed
      ? <img src={url} alt="" referrerPolicy="no-referrer" className="h-full w-full object-cover" onError={() => setFailed(true)} />
      : <div className="flex h-full w-full items-center justify-center bg-[radial-gradient(circle_at_30%_20%,#554a18,#1a1a1a_62%)]"><span className="text-3xl font-black text-zolo-gold/80">{title.charAt(0).toUpperCase()}</span></div>}
  </div>
}

export function Skeleton({ className }: { className: string }) { return <div className={`animate-pulse rounded-lg bg-zolo-soft ${className}`} /> }
