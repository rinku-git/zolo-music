import { useEffect, useMemo, useRef, useState } from 'react'
import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useSearchParams } from 'react-router-dom'
import { ApiError, api, type Artist } from '../api'
import { Badge, Button, Card, Dialog, Empty, ErrorBox, Input, Notice, Spinner } from '../ui'

const PAGE_SIZE = 60
const MAX_IMAGE_BYTES = 10 * 1024 * 1024

function useDebounced(value: string, delay = 300) {
  const [out, setOut] = useState(value)
  useEffect(() => {
    const timer = window.setTimeout(() => setOut(value), delay)
    return () => window.clearTimeout(timer)
  }, [value, delay])
  return out
}

function initials(name: string) {
  const parts = name.trim().split(/\s+/).filter(Boolean)
  if (parts.length === 0) return '?'
  if (parts.length === 1) return parts[0].slice(0, 2).toUpperCase()
  return (parts[0][0] + parts[parts.length - 1][0]).toUpperCase()
}

function hue(name: string) {
  let h = 0
  for (const ch of name) h = (h * 31 + (ch.codePointAt(0) ?? 0)) >>> 0
  return h % 360
}

// ArtPlaceholder imita una portada: iniciales sobre un degradado estable por
// nombre. Evita depender de una imagen para los artistas sin foto.
function ArtPlaceholder({ name, className = '' }: { name: string; className?: string }) {
  const h = hue(name)
  return (
    <div
      className={`flex items-center justify-center ${className}`}
      style={{
        background: `linear-gradient(135deg, hsl(${h} 42% 24%), hsl(${(h + 48) % 360} 45% 10%))`,
      }}
      aria-hidden
    >
      <span className="text-3xl font-semibold tracking-wide text-white/70">{initials(name)}</span>
    </div>
  )
}

function ArtistImage({
  artist,
  variant = 'thumb',
  className = '',
}: {
  artist: Pick<Artist, 'id' | 'name' | 'image_sha256'>
  variant?: 'thumb' | 'full'
  className?: string
}) {
  const sha = artist.image_sha256
  const art = useQuery({
    queryKey: ['artist-art', artist.id, sha, variant],
    queryFn: () => api.artistArtBlob(artist.id, sha ?? '', variant),
    enabled: Boolean(sha),
    staleTime: Infinity,
    gcTime: Infinity,
    retry: false,
  })
  const [url, setUrl] = useState<string | null>(null)

  useEffect(() => {
    if (!art.data) {
      setUrl(null)
      return
    }
    const objectURL = URL.createObjectURL(art.data)
    setUrl(objectURL)
    return () => URL.revokeObjectURL(objectURL)
  }, [art.data])

  if (url) {
    return <img src={url} alt={artist.name} className={`object-cover ${className}`} />
  }
  if (art.isPending && sha) {
    return <div className={`animate-pulse bg-zolo-surface-variant ${className}`} />
  }
  return <ArtPlaceholder name={artist.name} className={className} />
}

function ArtistDialog({ artist, onClose }: { artist: Artist; onClose: () => void }) {
  const queryClient = useQueryClient()
  const detail = useQuery({
    queryKey: ['artist', artist.id],
    queryFn: () => api.artist(artist.id),
  })
  const [notice, setNotice] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [dragging, setDragging] = useState(false)
  const inputRef = useRef<HTMLInputElement>(null)

  const view = detail.data ?? artist
  const hasImage = Boolean(view.image_sha256)

  const refresh = () => {
    void queryClient.invalidateQueries({ queryKey: ['artists'] })
    void queryClient.invalidateQueries({ queryKey: ['artist', artist.id] })
    void queryClient.invalidateQueries({ queryKey: ['stats'] })
  }

  const upload = useMutation({
    mutationFn: (file: File) => api.uploadArtistArt(artist.id, file),
    onSuccess: () => {
      setError(null)
      setNotice('Imagen actualizada.')
      refresh()
    },
    onError: (err) => {
      setNotice(null)
      setError(err instanceof ApiError ? err.message : String(err))
    },
  })

  const remove = useMutation({
    mutationFn: () => api.deleteArtistArt(artist.id),
    onSuccess: () => {
      setError(null)
      setNotice('Imagen eliminada; se muestra el marcador.')
      refresh()
    },
    onError: (err) => {
      setNotice(null)
      setError(err instanceof ApiError ? err.message : String(err))
    },
  })

  const pick = (file?: File) => {
    if (!file) return
    if (!/^image\/(jpeg|png|webp)$/.test(file.type)) {
      setError('Formato no admitido. Usa JPEG, PNG o WebP.')
      return
    }
    if (file.size > MAX_IMAGE_BYTES) {
      setError('La imagen supera 10 MB.')
      return
    }
    upload.mutate(file)
  }

  const busy = upload.isPending || remove.isPending

  return (
    <Dialog open title={view.name} onClose={onClose}>
      <div className="space-y-4">
        <div className="grid gap-4 sm:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
          <div
            className={`relative aspect-square overflow-hidden rounded-xl border transition ${
              dragging ? 'border-zolo-gold ring-2 ring-zolo-gold/40' : 'border-zolo-outline'
            }`}
            onDragOver={(event) => {
              event.preventDefault()
              setDragging(true)
            }}
            onDragLeave={() => setDragging(false)}
            onDrop={(event) => {
              event.preventDefault()
              setDragging(false)
              pick(event.dataTransfer.files[0])
            }}
          >
            <ArtistImage artist={view} variant="full" className="h-full w-full" />
            {!hasImage && (
              <p className="absolute inset-x-0 bottom-0 bg-black/60 px-2 py-1 text-center text-[11px] text-zolo-muted">
                Sin imagen · arrastra una o usa el botón
              </p>
            )}
            {busy && (
              <div className="absolute inset-0 flex items-center justify-center bg-black/50">
                <Spinner label="Guardando…" />
              </div>
            )}
          </div>

          <div className="space-y-3">
            <div className="flex flex-wrap items-center gap-2">
              <Badge tone={hasImage ? 'emerald' : 'amber'}>
                {hasImage ? 'Con imagen' : 'Sin imagen'}
              </Badge>
              <Badge>{view.release_count} ediciones</Badge>
            </div>
            <p className="text-xs text-zolo-dim">
              La imagen se recorta al centro y se guarda en B2 en dos tamaños (320 y 1080 px).
            </p>
            <input
              ref={inputRef}
              type="file"
              accept="image/jpeg,image/png,image/webp"
              className="hidden"
              onChange={(event) => {
                pick(event.target.files?.[0])
                event.target.value = ''
              }}
            />
            <div className="flex flex-wrap gap-2">
              <Button variant="primary" onClick={() => inputRef.current?.click()} disabled={busy}>
                {hasImage ? 'Reemplazar imagen' : 'Subir imagen'}
              </Button>
              {hasImage && (
                <Button
                  variant="danger"
                  disabled={busy}
                  onClick={() => {
                    if (window.confirm(`¿Quitar la imagen de ${view.name}?`)) remove.mutate()
                  }}
                >
                  Quitar imagen
                </Button>
              )}
            </div>
            {error && (
              <p className="rounded-md border border-zolo-error/40 bg-zolo-error/10 px-3 py-2 text-sm text-zolo-error">
                {error}
              </p>
            )}
            {notice && <Notice>{notice}</Notice>}
          </div>
        </div>

        <div>
          <h3 className="mb-2 text-xs font-semibold uppercase tracking-wide text-zolo-dim">
            Ediciones en la biblioteca
          </h3>
          {detail.isPending && <Spinner />}
          <ErrorBox error={detail.error} />
          {detail.data && detail.data.releases.length === 0 && (
            <Empty>Este artista no tiene ediciones todavía.</Empty>
          )}
          {detail.data && detail.data.releases.length > 0 && (
            <ul className="divide-y divide-zolo-outline/50 rounded-lg border border-zolo-outline/60">
              {detail.data.releases.map((release) => (
                <li key={release.id} className="flex items-center justify-between gap-3 px-3 py-2">
                  <div className="min-w-0">
                    <p className="truncate text-sm text-zolo-text">{release.title}</p>
                    <p className="text-[11px] text-zolo-dim">
                      {release.year ?? 's. a.'} · {release.track_count}{' '}
                      {release.track_count === 1 ? 'pista' : 'pistas'}
                      {release.has_art ? ' · con carátula' : ''}
                    </p>
                  </div>
                  <Badge tone="zinc">{release.type}</Badge>
                </li>
              ))}
            </ul>
          )}
        </div>
      </div>
    </Dialog>
  )
}

export default function Library() {
  const [params, setParams] = useSearchParams()
  const [search, setSearch] = useState('')
  const debounced = useDebounced(search)
  const [missingOnly, setMissingOnly] = useState(params.get('missing') === '1')
  const [releasesOnly, setReleasesOnly] = useState(params.get('releases') === '1')
  const [selected, setSelected] = useState<Artist | null>(null)

  useEffect(() => {
    const next = new URLSearchParams()
    if (missingOnly) next.set('missing', '1')
    if (releasesOnly) next.set('releases', '1')
    setParams(next, { replace: true })
  }, [missingOnly, releasesOnly, setParams])

  const artistsQuery = useInfiniteQuery({
    queryKey: ['artists', debounced, missingOnly, releasesOnly],
    queryFn: ({ pageParam }) =>
      api.artists({
        q: debounced.trim() || undefined,
        missing_image: missingOnly ? 1 : undefined,
        with_releases: releasesOnly ? 1 : undefined,
        after: pageParam || undefined,
        limit: PAGE_SIZE,
      }),
    initialPageParam: '',
    getNextPageParam: (last) => last.next_after,
  })

  const artists = useMemo(
    () => artistsQuery.data?.pages.flatMap((page) => page.artists) ?? [],
    [artistsQuery.data],
  )

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold text-zolo-text">Biblioteca</h1>
          <p className="text-sm text-zolo-dim">
            Artistas de la instancia. Añade o cambia su foto sin salir del panel.
          </p>
        </div>
        <Badge tone="zinc">{artists.length} visibles</Badge>
      </div>

      <Card>
        <div className="flex flex-wrap items-center gap-3">
          <Input
            className="max-w-sm"
            placeholder="Buscar artista…"
            value={search}
            onChange={(event) => setSearch(event.target.value)}
          />
          <label className="inline-flex items-center gap-2 text-sm text-zolo-muted">
            <input
              type="checkbox"
              className="h-4 w-4 rounded border-zolo-outline bg-zolo-graphite accent-zolo-gold"
              checked={missingOnly}
              onChange={(event) => setMissingOnly(event.target.checked)}
            />
            Solo sin imagen
          </label>
          <label className="inline-flex items-center gap-2 text-sm text-zolo-muted">
            <input
              type="checkbox"
              className="h-4 w-4 rounded border-zolo-outline bg-zolo-graphite accent-zolo-gold"
              checked={releasesOnly}
              onChange={(event) => setReleasesOnly(event.target.checked)}
            />
            Solo con ediciones
          </label>
          {(search || missingOnly || releasesOnly) && (
            <Button
              variant="ghost"
              onClick={() => {
                setSearch('')
                setMissingOnly(false)
                setReleasesOnly(false)
              }}
            >
              Limpiar filtros
            </Button>
          )}
        </div>
      </Card>

      <ErrorBox error={artistsQuery.error} />

      {artistsQuery.isPending && <Spinner label="Cargando biblioteca…" />}

      {!artistsQuery.isPending && artists.length === 0 && (
        <Empty>
          {search || missingOnly || releasesOnly
            ? 'No hay artistas que coincidan con el filtro.'
            : 'La biblioteca está vacía. Sube música para empezar.'}
        </Empty>
      )}

      <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5">
        {artists.map((artist) => (
          <button
            key={artist.id}
            type="button"
            onClick={() => setSelected(artist)}
            className="group overflow-hidden rounded-xl border border-zolo-outline/60 bg-zolo-surface text-left transition hover:border-zolo-gold/50 hover:bg-zolo-surface"
          >
            <div className="relative aspect-square overflow-hidden">
              <ArtistImage
                artist={artist}
                className="h-full w-full transition duration-300 group-hover:scale-[1.03]"
              />
              <div className="absolute inset-0 flex items-end justify-center bg-gradient-to-t from-black/80 via-black/0 to-black/0 opacity-0 transition group-hover:opacity-100">
                <span className="mb-3 rounded-full bg-zolo-gold px-3 py-1 text-[11px] font-semibold text-black">
                  {artist.image_sha256 ? 'Cambiar imagen' : 'Añadir imagen'}
                </span>
              </div>
            </div>
            <div className="flex items-start justify-between gap-2 p-3">
              <div className="min-w-0">
                <p className="truncate text-sm font-medium text-zolo-text">{artist.name}</p>
                <p className="text-[11px] text-zolo-dim">
                  {artist.release_count} {artist.release_count === 1 ? 'edición' : 'ediciones'}
                </p>
              </div>
              <span
                className={`mt-1 h-2 w-2 shrink-0 rounded-full ${
                  artist.image_sha256 ? 'bg-zolo-gold' : 'bg-orange-400/80'
                }`}
                title={artist.image_sha256 ? 'Con imagen' : 'Sin imagen'}
              />
            </div>
          </button>
        ))}
      </div>

      {artistsQuery.hasNextPage && (
        <div className="flex justify-center">
          <Button
            onClick={() => void artistsQuery.fetchNextPage()}
            disabled={artistsQuery.isFetchingNextPage}
          >
            {artistsQuery.isFetchingNextPage ? 'Cargando…' : 'Cargar más'}
          </Button>
        </div>
      )}

      {selected && <ArtistDialog artist={selected} onClose={() => setSelected(null)} />}
    </div>
  )
}
