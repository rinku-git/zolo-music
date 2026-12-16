import { useCallback, useEffect, useRef, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { ApiError, api, putFile, sha256Hex, type UploadResult } from '../api'
import { formatBytes, shortHash } from '../format'
import { Badge, Button, Card, Notice } from '../ui'

type Status =
  | 'queued'
  | 'hashing'
  | 'checking'
  | 'uploading'
  | 'processing'
  | 'done'
  | 'exists'
  | 'error'

type Kind = 'audio' | 'artistImage'

interface Item {
  id: string
  kind: Kind
  file: File
  /** Ruta relativa dentro de la carpeta elegida (solo en subidas por carpeta). */
  path?: string
  /** Nombre del artista deducido de la carpeta que contiene folder.jpg. */
  artistHint?: string
  status: Status
  progress: number
  sha?: string
  message?: string
  tags?: UploadResult['tags']
  error?: string
}

const statusLabel: Record<Status, string> = {
  queued: 'En cola',
  hashing: 'Calculando SHA-256',
  checking: 'Comprobando',
  uploading: 'Subiendo a B2',
  processing: 'Leyendo etiquetas',
  done: 'Listo',
  exists: 'Ya existe',
  error: 'Error',
}

const statusTone: Record<Status, 'zinc' | 'emerald' | 'amber' | 'red' | 'sky'> = {
  queued: 'zinc',
  hashing: 'sky',
  checking: 'sky',
  uploading: 'amber',
  processing: 'amber',
  done: 'emerald',
  exists: 'sky',
  error: 'red',
}

const maxBytes = 200 * 1024 * 1024
const maxImageBytes = 10 * 1024 * 1024

function isMP3(file: File) {
  return file.type === 'audio/mpeg' || file.name.toLowerCase().endsWith('.mp3')
}

function isArtistImage(file: File) {
  return /^folder\.(jpe?g|png|webp)$/i.test(file.name)
}

export default function Upload() {
  const queryClient = useQueryClient()
  const [items, setItems] = useState<Item[]>([])
  const [dragging, setDragging] = useState(false)
  const [rejected, setRejected] = useState<string[]>([])
  const inputRef = useRef<HTMLInputElement>(null)
  const folderInputRef = useRef<HTMLInputElement>(null)
  const pending = useRef<Item[]>([])
  const running = useRef(false)

  useEffect(() => {
    // webkitdirectory no está tipado en React; se activa sobre el input real.
    folderInputRef.current?.setAttribute('webkitdirectory', '')
    folderInputRef.current?.setAttribute('directory', '')
  }, [])

  const patch = useCallback((id: string, change: Partial<Item>) => {
    setItems((prev) => prev.map((item) => (item.id === id ? { ...item, ...change } : item)))
  }, [])

  const runArtistImage = useCallback(
    async (item: Item) => {
      const name = item.artistHint?.trim()
      patch(item.id, { status: 'checking' })
      try {
        if (!name) throw new Error('no se pudo deducir el artista de la carpeta')
        const page = await api.artists({ q: name, limit: 25 })
        const wanted = name.toLocaleLowerCase()
        const match = page.artists.find(
          (artist) => artist.name.trim().toLocaleLowerCase() === wanted,
        )
        if (!match) {
          patch(item.id, {
            status: 'exists',
            progress: 100,
            message: `No hay ningún artista llamado “${name}”; imagen omitida`,
          })
          return
        }
        if (match.image_sha256) {
          patch(item.id, {
            status: 'exists',
            progress: 100,
            message: `${match.name} ya tiene imagen`,
          })
          return
        }
        patch(item.id, { status: 'uploading', progress: 50 })
        await api.uploadArtistArt(match.id, item.file)
        patch(item.id, {
          status: 'done',
          progress: 100,
          message: `Imagen de artista actualizada (${match.name})`,
        })
        void queryClient.invalidateQueries({ queryKey: ['artists'] })
        void queryClient.invalidateQueries({ queryKey: ['artist', match.id] })
        void queryClient.invalidateQueries({ queryKey: ['stats'] })
      } catch (err) {
        patch(item.id, {
          status: 'error',
          error: err instanceof ApiError ? err.message : String(err),
        })
      }
    },
    [patch, queryClient],
  )

  const runAudio = useCallback(
    async (item: Item) => {
      const { id, file } = item
      patch(id, { status: 'hashing' })
      try {
        const sha = await sha256Hex(file)
        patch(id, { sha, status: 'checking' })

        const check = await api.checkHashes([sha])
        if ((check.existing ?? []).includes(sha)) {
          patch(id, { status: 'exists', progress: 100, message: 'Ya está en el catálogo' })
          return
        }

        patch(id, { status: 'uploading', progress: 0 })
        const presign = await api.presignAudio(sha, file.size)
        if (!presign.url) throw new Error('la API no devolvió una URL de subida')
        await putFile(presign.url, file, (progress) => patch(id, { progress }))

        patch(id, { status: 'processing', progress: 100 })
        const result = await api.completeUpload({
          sha256: sha,
          size: file.size,
          name: item.path ?? file.name,
        })
        patch(id, {
          status: 'done',
          tags: result.tags,
          message: result.track.existing
            ? 'Ya existía; se enlazó la edición'
            : 'Agregado al catálogo',
        })
        void queryClient.invalidateQueries({ queryKey: ['stats'] })
      } catch (err) {
        patch(id, {
          status: 'error',
          error: err instanceof ApiError ? err.message : String(err),
        })
      }
    },
    [patch, queryClient],
  )

  const drain = useCallback(async () => {
    if (running.current) return
    running.current = true
    try {
      while (pending.current.length > 0) {
        const next = pending.current.shift()
        if (!next) break
        if (next.kind === 'artistImage') await runArtistImage(next)
        else await runAudio(next)
      }
    } finally {
      running.current = false
    }
  }, [runAudio, runArtistImage])

  const addFiles = useCallback(
    (files: File[]) => {
      const accepted: Item[] = []
      const rejections: string[] = []
      for (const file of files) {
        if (!isMP3(file)) {
          rejections.push(`${file.name}: solo se aceptan MP3`)
          continue
        }
        if (file.size > maxBytes) {
          rejections.push(`${file.name}: supera 200 MB`)
          continue
        }
        accepted.push({
          id: crypto.randomUUID(),
          kind: 'audio',
          file,
          status: 'queued',
          progress: 0,
        })
      }
      setRejected(rejections)
      if (accepted.length === 0) return
      setItems((prev) => [...accepted, ...prev])
      pending.current.push(...accepted)
      void drain()
    },
    [drain],
  )

  const addFolder = useCallback(
    (files: File[]) => {
      const audio: Item[] = []
      const images: Item[] = []
      const rejections: string[] = []
      let ignored = 0
      const sorted = [...files].sort((a, b) =>
        (a.webkitRelativePath || a.name).localeCompare(b.webkitRelativePath || b.name),
      )
      for (const file of sorted) {
        const rel = file.webkitRelativePath || file.name
        if (isMP3(file)) {
          if (file.size > maxBytes) {
            rejections.push(`${rel}: supera 200 MB`)
            continue
          }
          audio.push({
            id: crypto.randomUUID(),
            kind: 'audio',
            file,
            path: rel,
            status: 'queued',
            progress: 0,
          })
          continue
        }
        if (isArtistImage(file)) {
          if (file.size > maxImageBytes) {
            rejections.push(`${rel}: la imagen supera 10 MB`)
            continue
          }
          const parts = rel.split('/')
          const folder = parts.length >= 2 ? parts[parts.length - 2] : ''
          images.push({
            id: crypto.randomUUID(),
            kind: 'artistImage',
            file,
            path: rel,
            artistHint: folder,
            status: 'queued',
            progress: 0,
          })
          continue
        }
        ignored++
      }
      if (ignored > 0) {
        rejections.push(`Se ignoraron ${ignored} archivos que no son MP3 ni folder.jpg/png/webp`)
      }
      setRejected(rejections)
      const accepted = [...audio, ...images]
      if (accepted.length === 0) return
      setItems((prev) => [...accepted, ...prev])
      // Primero el audio (crea artistas) y después las imágenes de artista.
      pending.current.push(...accepted)
      void drain()
    },
    [drain],
  )

  const finished = items.filter((item) => ['done', 'exists', 'error'].includes(item.status))
  const active = items.filter((item) => !['done', 'exists', 'error'].includes(item.status))
  const uploaded = items.filter((item) => item.status === 'done').length
  const duplicates = items.filter((item) => item.status === 'exists').length
  const failed = items.filter((item) => item.status === 'error').length

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-xl font-semibold text-zolo-text">Subir música</h1>
        <p className="text-sm text-zolo-dim">
          El audio viaja directo del navegador a B2; el servidor valida el SHA-256, lee etiquetas y
          carátula, y registra artistas, edición y grabación.
        </p>
      </div>

      <Card
        title="Archivos"
        description="Solo MP3, hasta 200 MB por archivo. Al elegir una carpeta se recorren sus subcarpetas y un folder.jpg/png/webp se usa como imagen del artista si no tiene una. La deduplicación es por SHA-256."
        actions={
          <>
            <Button variant="primary" onClick={() => inputRef.current?.click()}>
              Elegir archivos
            </Button>
            <Button variant="ghost" onClick={() => folderInputRef.current?.click()}>
              Elegir carpeta
            </Button>
            {finished.length > 0 && (
              <Button
                variant="ghost"
                onClick={() =>
                  setItems((prev) =>
                    prev.filter((item) => !['done', 'exists', 'error'].includes(item.status)),
                  )
                }
              >
                Limpiar terminados
              </Button>
            )}
          </>
        }
      >
        <input
          ref={inputRef}
          type="file"
          accept=".mp3,audio/mpeg"
          multiple
          hidden
          onChange={(event) => {
            if (event.target.files) addFiles(Array.from(event.target.files))
            event.target.value = ''
          }}
        />
        <input
          ref={folderInputRef}
          type="file"
          multiple
          hidden
          onChange={(event) => {
            if (event.target.files) addFolder(Array.from(event.target.files))
            event.target.value = ''
          }}
        />

        <div
          role="button"
          tabIndex={0}
          onClick={() => inputRef.current?.click()}
          onKeyDown={(event) => {
            if (event.key === 'Enter' || event.key === ' ') inputRef.current?.click()
          }}
          onDragOver={(event) => {
            event.preventDefault()
            setDragging(true)
          }}
          onDragLeave={() => setDragging(false)}
          onDrop={(event) => {
            event.preventDefault()
            setDragging(false)
            addFiles(Array.from(event.dataTransfer.files))
          }}
          className={`flex cursor-pointer flex-col items-center justify-center gap-1 rounded-lg border-2 border-dashed px-4 py-10 text-center transition ${
            dragging
              ? 'border-zolo-gold bg-zolo-gold/10'
              : 'border-zolo-outline bg-zolo-graphite/60 hover:border-zolo-gold/60'
          }`}
        >
          <p className="text-sm font-medium text-zolo-text">Arrastra los MP3 aquí</p>
          <p className="text-xs text-zolo-dim">o haz clic para elegirlos, o usa “Elegir carpeta”</p>
        </div>

        {rejected.length > 0 && (
          <div className="mt-3 space-y-1">
            {rejected.map((reason) => (
              <Notice key={reason} tone="amber">
                {reason}
              </Notice>
            ))}
          </div>
        )}

        <div className="mt-4 flex flex-wrap gap-4 text-xs text-zolo-muted">
          <span>
            En curso: <strong className="tabular-nums text-zolo-text">{active.length}</strong>
          </span>
          <span>
            Listos: <strong className="tabular-nums text-zolo-gold">{uploaded}</strong>
          </span>
          <span>
            Duplicados: <strong className="tabular-nums text-sky-300">{duplicates}</strong>
          </span>
          <span>
            Errores: <strong className="tabular-nums text-zolo-error">{failed}</strong>
          </span>
        </div>

        {items.length === 0 ? (
          <p className="py-8 text-center text-sm text-zolo-dim">
            Todavía no hay archivos en esta sesión.
          </p>
        ) : (
          <ul className="mt-4 divide-y divide-zolo-outline/50 rounded-lg border border-zolo-outline/60">
            {items.map((item) => (
              <li key={item.id} className="px-3 py-3">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="min-w-0">
                    <p className="truncate text-sm text-zolo-text">
                      {item.path ?? item.file.name}
                    </p>
                    <p className="text-[11px] text-zolo-dim">
                      {item.kind === 'artistImage' && 'Imagen de artista · '}
                      {formatBytes(item.file.size)}
                      {item.sha && ` · ${shortHash(item.sha)}`}
                    </p>
                  </div>
                  <Badge tone={statusTone[item.status]}>{statusLabel[item.status]}</Badge>
                </div>

                {(item.status === 'uploading' || (item.status === 'processing' && item.progress > 0)) && (
                  <div className="mt-2 h-1.5 w-full overflow-hidden rounded bg-zolo-surface-variant">
                    <div
                      className="h-full rounded bg-zolo-gold transition-[width]"
                      style={{ width: `${item.progress}%` }}
                    />
                  </div>
                )}

                {item.status === 'done' && item.tags && (
                  <p className="mt-2 text-xs text-zolo-muted">
                    <span className="text-zolo-text">{item.tags.title}</span>
                    {item.tags.artist && ` · ${item.tags.artist}`}
                    {item.tags.album && ` · ${item.tags.album}`}
                    {item.tags.disc && ` · disco ${item.tags.disc}`}
                    {item.tags.track && ` · pista ${item.tags.track}`}
                    {item.message && <span className="text-zolo-gold"> · {item.message}</span>}
                  </p>
                )}

                {item.status === 'done' && !item.tags && item.message && (
                  <p className="mt-2 text-xs text-zolo-gold">{item.message}</p>
                )}

                {(item.status === 'exists' || item.status === 'error') && (
                  <p
                    className={`mt-2 text-xs ${
                      item.status === 'error' ? 'text-zolo-error' : 'text-sky-300'
                    }`}
                  >
                    {item.error ?? item.message}
                  </p>
                )}
              </li>
            ))}
          </ul>
        )}

        <p className="mt-4 text-[11px] text-zolo-dim">
          Los avisos de curaduría aparecen en la próxima reconciliación; la búsqueda y el tipo de
          edición se actualizan al registrar cada archivo. ¿Subes una biblioteca completa? Puedes
          elegir la carpeta aquí o usar{' '}
          <code className="rounded bg-zolo-surface-variant px-1 py-0.5 text-zolo-muted">musicapp-sync sync</code>{' '}
          desde tu equipo para reanudar tras cortes.
        </p>
      </Card>
    </div>
  )
}
