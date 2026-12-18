import { useQuery } from '@tanstack/react-query'
import { Link } from 'react-router-dom'
import { api, type Release, type Artist, type Track } from '../api'
import { Cover, Icon, Skeleton } from '../components'

function Section({ title, children }: { title: string; children: React.ReactNode }) { return <section className="mb-9"><div className="mb-4 flex items-end justify-between"><h2 className="text-xl font-bold tracking-tight">{title}</h2><button className="text-xs font-semibold text-zolo-muted hover:text-white">Ver todo</button></div>{children}</section> }

export default function Home({ onPlay }: { onPlay: (tracks: Track[], index?: number) => void }) {
  const releases = useQuery({ queryKey:['home-releases'], queryFn:()=>api.releases(12) })
  const artists = useQuery({ queryKey:['home-artists'], queryFn:()=>api.artists(10) })
  const recent = useQuery({ queryKey:['home-recent'], queryFn:()=>api.recent(12) })
  const hour = new Date().getHours(); const greeting = hour < 12 ? 'Buenos días' : hour < 19 ? 'Buenas tardes' : 'Buenas noches'
  return <div className="mx-auto max-w-[1500px]">
    <header className="mb-7"><p className="text-sm text-zolo-gold">Tu biblioteca</p><h1 className="mt-1 text-3xl font-black tracking-tight sm:text-4xl">{greeting}</h1></header>
    <Section title="Escuchado recientemente">
      {recent.isLoading ? <div className="grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-4">{Array.from({length:8}).map((_,i)=><Skeleton key={i} className="h-20"/> )}</div> : (() => {
        const recentTracks: Track[] = (recent.data?.tracks ?? []).filter((track) => track.has_file).map((track) => ({ id: track.id, title: track.title, artist: track.artists?.join(', ') || 'Zolo', artists: track.artists, duration_ms: track.duration_ms, art_url: track.art_url }))
        return <div className="grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
          {recentTracks.slice(0,8).map((track)=><button key={track.id} onClick={()=>onPlay(recentTracks, recentTracks.indexOf(track))} className="group flex h-20 items-center overflow-hidden rounded-lg bg-zolo-raised text-left transition hover:bg-zolo-soft"><Cover src={track.art_url} title={track.title} className="h-20 w-20 shrink-0 rounded-none"/><span className="min-w-0 flex-1 px-3"><span className="block truncate text-sm font-bold">{track.title}</span><span className="mt-1 block truncate text-xs text-zolo-muted">{track.artist}</span></span><span className="mr-3 hidden h-9 w-9 items-center justify-center rounded-full bg-zolo-gold text-black shadow-lg transition group-hover:flex"><Icon name="play" size={18}/></span></button>)}
          {!recentTracks.length && <Empty text="Aún no tienes reproducciones recientes" />}
        </div>
      })()}
    </Section>
    <Section title="Novedades para ti"><div className="grid grid-cols-2 gap-4 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 xl:grid-cols-6">
      {releases.isLoading ? Array.from({length:6}).map((_,i)=><Skeleton key={i} className="aspect-[4/5]"/> ) : releases.data?.releases.map((release)=><ReleaseCard key={release.id} release={release}/>)}
    </div></Section>
    <Section title="Artistas"><div className="grid grid-cols-2 gap-4 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 xl:grid-cols-6">
      {artists.isLoading ? Array.from({length:6}).map((_,i)=><Skeleton key={i} className="aspect-square rounded-full"/> ) : artists.data?.artists.map((artist)=><ArtistCard key={artist.id} artist={artist}/>)}
    </div></Section>
  </div>
}

function Empty({ text }: { text: string }) { return <div className="col-span-full rounded-xl border border-dashed border-white/10 px-6 py-10 text-center text-sm text-zolo-muted">{text}</div> }
function ReleaseCard({ release }: { release: Release }) { return <Link to={`/release/${release.id}`} className="group text-left"><Cover src={release.art_url} title={release.title} className="aspect-square w-full shadow-[0_16px_30px_-24px_rgba(0,0,0,.9)] transition group-hover:-translate-y-1"/><p className="mt-3 truncate text-sm font-bold">{release.title}</p><p className="mt-1 truncate text-xs text-zolo-muted">{release.album_artist?.name ?? release.type}{release.year ? ` · ${release.year}`:''}</p></Link> }
function ArtistCard({ artist }: { artist: Artist }) { return <Link to={`/artist/${artist.id}`} className="group text-left"><Cover src={artist.art_url_full ?? artist.art_url} title={artist.name} round className="aspect-square w-full shadow-[0_16px_30px_-24px_rgba(0,0,0,.9)] transition group-hover:-translate-y-1"/><p className="mt-3 truncate text-center text-sm font-bold">{artist.name}</p></Link> }
