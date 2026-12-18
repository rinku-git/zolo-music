import { createContext, useContext, useState, type ReactNode } from 'react'
import { BrowserRouter, Navigate, NavLink, Route, Routes, useLocation } from 'react-router-dom'
import { logout, useSession, type Track } from './api'
import { Logo } from './Brand'
import { Icon } from './components'
import Login from './pages/Login'
import Home from './pages/Home'
import Search from './pages/Search'
import Library from './pages/Library'
import Favorites from './pages/Favorites'
import Player from './Player'

const basename = import.meta.env.BASE_URL.replace(/\/$/, '')
const PlayContext = createContext<(tracks: Track[], index?: number) => void>(() => {})
export function usePlay() { return useContext(PlayContext) }

function Layout({ children }: { children: ReactNode }) {
  const session = useSession()
  const [queue, setQueue] = useState<Track[]>([])
  const [index, setIndex] = useState(0)
  const play = (tracks: Track[], selected = 0) => { setQueue(tracks); setIndex(selected) }
  const location = useLocation()
  const nav = [
    { to: '/', label: 'Inicio', icon: 'home' as const, end: true },
    { to: '/search', label: 'Buscar', icon: 'search' as const },
    { to: '/library', label: 'Biblioteca', icon: 'library' as const },
    { to: '/favorites', label: 'Favoritos', icon: 'heart' as const },
  ]
  return <PlayContext.Provider value={play}><div className="min-h-screen bg-zolo-black">
    <aside className="fixed bottom-0 left-0 top-0 hidden w-[236px] flex-col border-r border-white/6 bg-[#0d0d0d] md:flex">
      <div className="px-7 py-6"><Logo /></div>
      <nav className="px-3"><p className="mb-2 px-4 text-[10px] font-bold uppercase tracking-[.18em] text-zolo-dim">Explorar</p>{nav.map((item)=><NavLink key={item.to} to={item.to} end={item.end} className={({isActive})=>`mb-1 flex h-11 items-center gap-3 rounded-lg px-4 text-sm font-semibold transition ${isActive?'bg-zolo-raised text-zolo-gold':'text-zolo-muted hover:bg-white/5 hover:text-white'}`}><Icon name={item.icon} size={19}/>{item.label}</NavLink>)}</nav>
      <div className="mt-auto px-3 pb-24"><button onClick={()=>void logout()} className="flex h-10 w-full items-center gap-3 rounded-lg px-4 text-sm text-zolo-muted hover:bg-white/5 hover:text-white"><Icon name="logout" size={18}/>Cerrar sesión</button><div className="mt-3 border-t border-white/6 px-4 pt-4 text-[11px] text-zolo-dim"><p>{session?.user.username}</p><p className="mt-1 text-zolo-gold/70">Oyente</p></div></div>
    </aside>
    <main className="min-h-screen pb-[176px] md:ml-[236px] md:pb-[86px]"><div key={location.pathname} className="px-4 py-5 sm:px-6 sm:py-7 lg:px-8">{children}</div></main>
    <nav className="fixed bottom-[86px] left-0 right-0 z-30 grid h-[58px] grid-cols-4 border-t border-white/8 bg-[#0d0d0d]/95 backdrop-blur md:hidden">{nav.map((item)=><NavLink key={item.to} to={item.to} end={item.end} className={({isActive})=>`flex flex-col items-center justify-center gap-1 text-[10px] ${isActive?'text-zolo-gold':'text-zolo-muted'}`}><Icon name={item.icon} size={20}/>{item.label}</NavLink>)}</nav>
    <Player queue={queue} index={index} setIndex={setIndex} />
  </div></PlayContext.Provider>
}

function Protected({ children }: { children: ReactNode }) { const session=useSession(); if (!session) return <Navigate to="/login" replace />; if (session.user.role !== 'listener') return <Navigate to="/login" replace />; return <Layout>{children}</Layout> }

function HomeRoute() { return <Home onPlay={usePlay()} /> }
function SearchRoute() { return <Search onPlay={usePlay()} /> }
function FavoritesRoute() { return <Favorites onPlay={usePlay()} /> }

export default function App() {
  return <BrowserRouter basename={basename || undefined}><Routes>
    <Route path="/login" element={<Login/>}/>
    <Route path="/" element={<Protected><HomeRoute /></Protected>}/>
    <Route path="/search" element={<Protected><SearchRoute /></Protected>}/>
    <Route path="/library" element={<Protected><Library/></Protected>}/>
    <Route path="/favorites" element={<Protected><FavoritesRoute /></Protected>}/>
    <Route path="*" element={<Navigate to="/" replace/>}/>
  </Routes></BrowserRouter>
}
