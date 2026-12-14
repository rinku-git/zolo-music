import { useCallback, useRef, useState } from 'react'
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

interface Item {
  id: string
  file: File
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

function isMP3(file: File) {
  return file.type === 'audio/mpeg' || file.name.toLowerCase().endsWith('.mp3')
}

export default function Upload() {
  const queryClient = useQueryClient()
  const [items, setItems] = useState<Item[]>([])
  const [dragging, setDragging] = useState(false)
  const [rejected, setRejected] = useState<string[]>([])
  const inputRef = useRef<HTMLInputElement>(null)
  const pending = useRef<{ id: string; file: File }[]>([])
  const running = useRef(false)

  const patch = useCallback((id: string, change: Partial<Item>) => {
    setItems((prev) => prev.map((item) => (item.id === id ? { ...item, ...change } : item)))
  }, [])

  const runOne = useCallback(
    async (id: string, file: File) => {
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
          name: file.name,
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
        await runOne(next.id, next.file)
      }
    } finally {
      running.current = false
    }
  }, [runOne])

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
        accepted.push({ id: crypto.randomUUID(), file, status: 'queued', progress: 0 })
      }
      setRejected(rejections)
      if (accepted.length === 0) return
      setItems((prev) => [...accepted, ...prev])
      pending.current.push(...accepted.map(({ id, file }) => ({ id, file })))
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
        <h1 className="text-xl font-semibold text-zinc-100">Subir música</h1>
        <p className="text-sm text-zinc-500">
          El audio viaja directo del navegador a B2; el servidor valida el SHA-256, lee etiquetas y
          carátula, y registra artistas, edición y grabación.
        </p>
      </div>

      <Card
        title="Archivos"
        description="Solo MP3, hasta 200 MB por archivo. La deduplicación es por SHA-256."
        actions={
          <>
            <Button variant="primary" onClick={() => inputRef.current?.click()}>
              Elegir archivos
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
              ? 'border-emerald-500 bg-emerald-950/20'
              : 'border-zinc-700 bg-zinc-950/40 hover:border-zinc-500'
          }`}
        >
          <p className="text-sm font-medium text-zinc-200">Arrastra los MP3 aquí</p>
          <p className="text-xs text-zinc-500">o haz clic para elegirlos</p>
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

        <div className="mt-4 flex flex-wrap gap-4 text-xs text-zinc-400">
          <span>
            En curso: <strong className="tabular-nums text-zinc-200">{active.length}</strong>
          </span>
          <span>
            Listos: <strong className="tabular-nums text-emerald-300">{uploaded}</strong>
          </span>
          <span>
            Duplicados: <strong className="tabular-nums text-sky-300">{duplicates}</strong>
          </span>
          <span>
            Errores: <strong className="tabular-nums text-red-300">{failed}</strong>
          </span>
        </div>

        {items.length === 0 ? (
          <p className="py-8 text-center text-sm text-zinc-500">
            Todavía no hay archivos en esta sesión.
          </p>
        ) : (
          <ul className="mt-4 divide-y divide-zinc-800 rounded-lg border border-zinc-800">
            {items.map((item) => (
              <li key={item.id} className="px-3 py-3">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="min-w-0">
                    <p className="truncate text-sm text-zinc-200">{item.file.name}</p>
                    <p className="text-[11px] text-zinc-500">
                      {formatBytes(item.file.size)}
                      {item.sha && ` · ${shortHash(item.sha)}`}
                    </p>
                  </div>
                  <Badge tone={statusTone[item.status]}>{statusLabel[item.status]}</Badge>
                </div>

                {(item.status === 'uploading' || (item.status === 'processing' && item.progress > 0)) && (
                  <div className="mt-2 h-1.5 w-full overflow-hidden rounded bg-zinc-800">
                    <div
                      className="h-full rounded bg-emerald-500 transition-[width]"
                      style={{ width: `${item.progress}%` }}
                    />
                  </div>
                )}

                {item.status === 'done' && item.tags && (
                  <p className="mt-2 text-xs text-zinc-400">
                    <span className="text-zinc-200">{item.tags.title}</span>
                    {item.tags.artist && ` · ${item.tags.artist}`}
                    {item.tags.album && ` · ${item.tags.album}`}
                    {item.tags.track && ` · pista ${item.tags.track}`}
                    {item.message && <span className="text-emerald-400"> · {item.message}</span>}
                  </p>
                )}

                {(item.status === 'exists' || item.status === 'error') && (
                  <p
                    className={`mt-2 text-xs ${
                      item.status === 'error' ? 'text-red-300' : 'text-sky-300'
                    }`}
                  >
                    {item.error ?? item.message}
                  </p>
                )}
              </li>
            ))}
          </ul>
        )}

        <p className="mt-4 text-[11px] text-zinc-500">
          Los avisos de curaduría aparecen en la próxima reconciliación; la búsqueda y el tipo de
          edición se actualizan al registrar cada archivo. ¿Subes una biblioteca completa? Usa{' '}
          <code className="rounded bg-zinc-800 px-1 py-0.5 text-zinc-300">musicapp-sync sync</code>{' '}
          desde tu equipo.
        </p>
      </Card>
    </div>
  )
}
