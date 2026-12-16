import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, type Candidate } from '../api'
import { formatDate, formatMs, formatPercent } from '../format'
import { Badge, Button, Card, Empty, ErrorBox, Field, Select, Spinner } from '../ui'

function CandidateRow({ candidate }: { candidate: Candidate }) {
  const queryClient = useQueryClient()
  const resolve = useMutation({
    mutationFn: (accept: boolean) => api.resolveCandidate(candidate.id, accept),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['candidates'] })
      void queryClient.invalidateQueries({ queryKey: ['stats'] })
      void queryClient.invalidateQueries({ queryKey: ['review'] })
    },
  })

  function accept() {
    const ok = window.confirm(
      `Se fusionará «${candidate.candidate_title}» en «${candidate.base_title}» y la grabación duplicada quedará borrada. ¿Continuar?`,
    )
    if (ok) resolve.mutate(true)
  }

  const pending = candidate.status === 'pending'

  return (
    <li className="space-y-3 rounded-lg border border-zolo-outline/60 bg-zolo-surface p-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0 space-y-1">
          <div className="flex flex-wrap items-center gap-2">
            <Badge tone={candidate.status === 'pending' ? 'amber' : 'emerald'}>
              {candidate.status}
            </Badge>
            <Badge tone="sky">score {formatPercent(candidate.score)}</Badge>
            {candidate.duration_delta_ms != null && (
              <Badge>Δ {formatMs(candidate.duration_delta_ms)}</Badge>
            )}
          </div>
          <p className="text-sm text-zolo-text">
            {candidate.artists?.join(', ') || '—'} · {candidate.release_title}
            {candidate.disc_no ? ` · disco ${candidate.disc_no}` : ''}
            {candidate.track_no ? ` · pista ${candidate.track_no}` : ''}
          </p>
          <p className="text-xs text-zolo-dim">
            {formatDate(candidate.created_at)}
            {candidate.resolved_at ? ` · resuelto ${formatDate(candidate.resolved_at)}` : ''}
          </p>
        </div>
        {pending && (
          <div className="flex shrink-0 gap-2">
            <Button onClick={accept} disabled={resolve.isPending}>
              Fusionar
            </Button>
            <Button
              variant="danger"
              onClick={() => resolve.mutate(false)}
              disabled={resolve.isPending}
            >
              Rechazar
            </Button>
          </div>
        )}
      </div>

      <div className="grid gap-3 sm:grid-cols-2">
        <div className="rounded-md border border-zolo-outline/60 bg-zolo-graphite/70 p-3">
          <p className="text-[11px] font-medium uppercase tracking-wide text-zolo-gold">
            Grabación base
          </p>
          <p className="mt-1 text-sm text-zolo-text">{candidate.base_title}</p>
          <p className="text-xs text-zolo-dim">{formatMs(candidate.base_duration_ms)}</p>
        </div>
        <div className="rounded-md border border-zolo-outline/60 bg-zolo-graphite/70 p-3">
          <p className="text-[11px] font-medium uppercase tracking-wide text-orange-300">
            Posible duplicado
          </p>
          <p className="mt-1 text-sm text-zolo-text">{candidate.candidate_title}</p>
          <p className="text-xs text-zolo-dim">{formatMs(candidate.candidate_duration_ms)}</p>
        </div>
      </div>

      <ErrorBox error={resolve.error} />
    </li>
  )
}

export default function Candidates() {
  const [status, setStatus] = useState<'pending' | 'accepted' | 'rejected' | 'all'>('pending')
  const [cursors, setCursors] = useState<number[]>([])
  const after = cursors.length ? cursors[cursors.length - 1] : undefined

  const page = useQuery({
    queryKey: ['candidates', status, after],
    queryFn: () => api.candidates({ status, after, limit: 50 }),
  })

  function changeStatus(next: typeof status) {
    setStatus(next)
    setCursors([])
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold text-zolo-text">Grabaciones parecidas</h1>
          <p className="text-sm text-zolo-dim">
            Mismo título y artista con duración compatible. Fusionar mueve ediciones,
            playlists e historial a la grabación base.
          </p>
        </div>
        <Field label="Estado">
          <Select
            value={status}
            onChange={(event) => changeStatus(event.target.value as typeof status)}
          >
            <option value="pending">Pendientes</option>
            <option value="accepted">Aceptados</option>
            <option value="rejected">Rechazados</option>
            <option value="all">Todos</option>
          </Select>
        </Field>
      </div>

      {page.isPending && <Spinner />}
      <ErrorBox error={page.error} />

      {page.data && (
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
                disabled={!page.data.next_after}
                onClick={() => setCursors((values) => [...values, page.data!.next_after!])}
              >
                Siguiente
              </Button>
            </div>
          }
        >
          {page.data.candidates.length === 0 ? (
            <Empty>No hay candidatos con este filtro.</Empty>
          ) : (
            <ul className="space-y-3">
              {page.data.candidates.map((candidate) => (
                <CandidateRow key={candidate.id} candidate={candidate} />
              ))}
            </ul>
          )}
        </Card>
      )}
    </div>
  )
}
