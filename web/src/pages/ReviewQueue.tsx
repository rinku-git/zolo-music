import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, type ReviewItem } from '../api'
import { formatBytes, formatDate, formatMs, shortHash } from '../format'
import { Badge, Button, Card, Empty, ErrorBox, Field, Input, Select, Spinner } from '../ui'

const releaseTypes = ['album', 'single', 'ep', 'compilation', 'soundtrack', 'live', 'other']

function fieldTone(field: string) {
  if (field === 'position') return 'sky' as const
  if (field === 'duration') return 'red' as const
  return 'amber' as const
}

function OverrideForm({
  kind,
  id,
  field,
  label,
  initial = '',
  placeholder,
}: {
  kind: 'recording' | 'release'
  id: string
  field: string
  label: string
  initial?: string
  placeholder?: string
}) {
  const queryClient = useQueryClient()
  const [value, setValue] = useState(initial)
  const mutation = useMutation({
    mutationFn: () =>
      kind === 'recording'
        ? api.recordingOverride(id, field, value.trim())
        : api.releaseOverride(id, field, value.trim()),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['review'] })
      void queryClient.invalidateQueries({ queryKey: ['stats'] })
    },
  })

  return (
    <form
      onSubmit={(event) => {
        event.preventDefault()
        mutation.mutate()
      }}
      className="flex items-end gap-2"
    >
      <Field label={label} className="flex-1">
        <Input
          value={value}
          placeholder={placeholder}
          onChange={(event) => setValue(event.target.value)}
          required
        />
      </Field>
      <Button type="submit" disabled={mutation.isPending}>
        {mutation.isPending ? '…' : 'Guardar'}
      </Button>
      {mutation.isSuccess && <span className="pb-2 text-xs text-zolo-gold">Guardado</span>}
      {mutation.isError && (
        <span className="pb-2 text-xs text-zolo-error">
          {mutation.error instanceof Error ? mutation.error.message : 'Error'}
        </span>
      )}
    </form>
  )
}

function ReleaseTypeForm({ releaseId }: { releaseId: string }) {
  const queryClient = useQueryClient()
  const [value, setValue] = useState('')
  const mutation = useMutation({
    mutationFn: () => api.releaseOverride(releaseId, 'release_type', value),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['review'] })
      void queryClient.invalidateQueries({ queryKey: ['stats'] })
    },
  })

  return (
    <form
      onSubmit={(event) => {
        event.preventDefault()
        mutation.mutate()
      }}
      className="flex items-end gap-2"
    >
      <Field label="Tipo de edición" className="flex-1">
        <Select value={value} onChange={(event) => setValue(event.target.value)} required>
          <option value="" disabled>
            Elegir…
          </option>
          {releaseTypes.map((type) => (
            <option key={type} value={type}>
              {type}
            </option>
          ))}
        </Select>
      </Field>
      <Button type="submit" disabled={mutation.isPending || !value}>
        Guardar
      </Button>
      {mutation.isSuccess && <span className="pb-2 text-xs text-zolo-gold">Guardado</span>}
    </form>
  )
}

function ReviewRow({ item }: { item: ReviewItem }) {
  const queryClient = useQueryClient()
  const [open, setOpen] = useState(false)
  const track = item.track

  const resolve = useMutation({
    mutationFn: () => api.resolveReview(item.id),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['review'] })
      void queryClient.invalidateQueries({ queryKey: ['stats'] })
    },
  })

  const context = track
    ? [
        track.artists?.join(', ') || '—',
        track.release_title,
        track.disc_no ? `disco ${track.disc_no}` : null,
        track.track_no ? `pista ${track.track_no}` : null,
      ]
        .filter(Boolean)
        .join(' · ')
    : 'Sin edición asociada'

  return (
    <li className="space-y-3 rounded-lg border border-zolo-outline/60 bg-zolo-surface p-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0 space-y-1">
          <div className="flex flex-wrap items-center gap-2">
            <Badge tone={fieldTone(item.field)}>{item.field}</Badge>
            <Badge>{item.source}</Badge>
            {item.resolved_at && <Badge tone="emerald">resuelto</Badge>}
          </div>
          <p className="text-sm text-zolo-text">{item.reason}</p>
          <p className="text-xs text-zolo-muted">{context}</p>
          <p className="text-xs text-zolo-dim">
            {track?.recording_title && <>{track.recording_title} · </>}
            archivo {shortHash(item.file.sha256)} · {formatBytes(item.file.size_bytes)} ·{' '}
            {formatMs(item.file.duration_ms)} · {formatDate(item.created_at)}
          </p>
        </div>
        <div className="flex shrink-0 gap-2">
          {!item.resolved_at && (
            <Button onClick={() => resolve.mutate()} disabled={resolve.isPending}>
              {resolve.isPending ? 'Resolviendo…' : 'Resolver'}
            </Button>
          )}
          <Button variant="ghost" onClick={() => setOpen((value) => !value)}>
            {open ? 'Ocultar' : 'Detalle'}
          </Button>
        </div>
      </div>

      <ErrorBox error={resolve.error} />

      {open && (
        <div className="space-y-4 border-t border-zolo-outline/60 pt-3">
          {item.details != null && (
            <div>
              <p className="mb-1 text-xs font-medium text-zolo-dim">Detalle técnico</p>
              <pre className="max-h-40 overflow-auto rounded-md bg-zolo-graphite p-2 text-[11px] text-zolo-muted">
                {JSON.stringify(item.details, null, 2)}
              </pre>
            </div>
          )}
          {item.raw_tags != null && (
            <div>
              <p className="mb-1 text-xs font-medium text-zolo-dim">Etiquetas originales</p>
              <pre className="max-h-40 overflow-auto rounded-md bg-zolo-graphite p-2 text-[11px] text-zolo-muted">
                {JSON.stringify(item.raw_tags, null, 2)}
              </pre>
            </div>
          )}
          {track && (
            <div className="grid gap-4 md:grid-cols-2">
              <div className="space-y-2">
                <p className="text-xs font-medium text-zolo-dim">Corregir grabación</p>
                <OverrideForm
                  kind="recording"
                  id={track.recording_id}
                  field="title"
                  label="Título"
                  initial={track.recording_title}
                />
              </div>
              <div className="space-y-2">
                <p className="text-xs font-medium text-zolo-dim">Corregir edición</p>
                <ReleaseTypeForm releaseId={track.release_id} />
                <OverrideForm
                  kind="release"
                  id={track.release_id}
                  field="title"
                  label="Título de la edición"
                  initial={track.release_title}
                />
                <OverrideForm
                  kind="release"
                  id={track.release_id}
                  field="year"
                  label="Año"
                  placeholder="2026"
                />
              </div>
            </div>
          )}
        </div>
      )}
    </li>
  )
}

export default function ReviewQueue() {
  const [status, setStatus] = useState<'open' | 'resolved' | 'all'>('open')
  const [cursors, setCursors] = useState<number[]>([])
  const after = cursors.length ? cursors[cursors.length - 1] : undefined

  const queue = useQuery({
    queryKey: ['review', status, after],
    queryFn: () => api.reviewQueue({ status, after, limit: 50 }),
  })

  function changeStatus(next: 'open' | 'resolved' | 'all') {
    setStatus(next)
    setCursors([])
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold text-zolo-text">Cola de revisión</h1>
          <p className="text-sm text-zolo-dim">
            Problemas de etiquetas, posiciones duplicadas y duraciones que no cuadran.
            {queue.data ? ` ${queue.data.open_total} abiertos.` : ''}
          </p>
        </div>
        <div className="flex items-end gap-2">
          <Field label="Estado">
            <Select
              value={status}
              onChange={(event) => changeStatus(event.target.value as typeof status)}
            >
              <option value="open">Abiertos</option>
              <option value="resolved">Resueltos</option>
              <option value="all">Todos</option>
            </Select>
          </Field>
        </div>
      </div>

      {queue.isPending && <Spinner />}
      <ErrorBox error={queue.error} />

      {queue.data && (
        <Card
          actions={
            <div className="flex gap-2">
              <Button
                disabled={cursors.length === 0}
                onClick={() => setCursors((values) => values.slice(0, -1))}
              >
                Anterior
              </Button>
              <Button
                disabled={!queue.data.next_after}
                onClick={() => setCursors((values) => [...values, queue.data!.next_after!])}
              >
                Siguiente
              </Button>
            </div>
          }
        >
          {queue.data.items.length === 0 ? (
            <Empty>No hay avisos con este filtro.</Empty>
          ) : (
            <ul className="space-y-3">
              {queue.data.items.map((item) => (
                <ReviewRow key={item.id} item={item} />
              ))}
            </ul>
          )}
        </Card>
      )}
    </div>
  )
}
