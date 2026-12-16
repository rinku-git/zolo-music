import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from 'react-router-dom'
import { api, type ReconcileSummary } from '../api'
import { formatBytes, formatDate } from '../format'
import { Button, Card, ErrorBox, Notice, Spinner, Stat } from '../ui'

export default function Dashboard() {
  const queryClient = useQueryClient()
  const [summary, setSummary] = useState<ReconcileSummary | null>(null)
  const stats = useQuery({ queryKey: ['stats'], queryFn: api.stats, refetchInterval: 30_000 })

  const reconcile = useMutation({
    mutationFn: api.reconcile,
    onSuccess: (result) => {
      setSummary(result)
      void queryClient.invalidateQueries({ queryKey: ['stats'] })
      void queryClient.invalidateQueries({ queryKey: ['review'] })
      void queryClient.invalidateQueries({ queryKey: ['candidates'] })
    },
  })

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold text-zolo-text">Estado de la biblioteca</h1>
          <p className="text-sm text-zolo-dim">
            Contadores del catálogo y de la cola de curaduría.
          </p>
        </div>
        <Button
          variant="primary"
          onClick={() => reconcile.mutate()}
          disabled={reconcile.isPending}
        >
          {reconcile.isPending ? 'Reconciliando…' : 'Reconciliar ahora'}
        </Button>
      </div>

      {stats.isPending && <Spinner />}
      <ErrorBox error={stats.error} />

      {stats.data && (
        <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
          <Stat label="Artistas" value={stats.data.artists} />
          <Link to="/library?missing=1" className="block transition hover:opacity-90">
            <Stat
              label="Artistas sin imagen"
              value={stats.data.artists_missing_image}
              hint="Añadir en la biblioteca →"
            />
          </Link>
          <Stat label="Ediciones" value={stats.data.releases} />
          <Stat label="Grabaciones" value={stats.data.recordings} />
          <Stat label="Archivos" value={stats.data.track_files} />
          <Stat label="Géneros" value={stats.data.genres} />
          <Stat label="Almacenamiento" value={formatBytes(stats.data.storage_bytes)} />
          <Link to="/review" className="block transition hover:opacity-90">
            <Stat label="Revisiones abiertas" value={stats.data.review_open} hint="Ir a la cola →" />
          </Link>
          <Link to="/candidates" className="block transition hover:opacity-90">
            <Stat
              label="Candidatos pendientes"
              value={stats.data.candidates_pending}
              hint="Posibles duplicados →"
            />
          </Link>
        </div>
      )}

      <Card
        title="Última reconciliación manual"
        description="Rellena búsqueda, ajusta tipos de edición, detecta problemas y crea candidatos."
      >
        {reconcile.isPending && <Spinner label="Ejecutando reconciliación…" />}
        <ErrorBox error={reconcile.error} />
        {summary && (
          <div className="space-y-3">
            <Notice>
              Terminada en {summary.duration_ms} ms · {formatDate(summary.finished_at)}
            </Notice>
            <dl className="grid grid-cols-2 gap-3 text-sm sm:grid-cols-4">
              <div>
                <dt className="text-xs text-zolo-dim">Vectores de búsqueda</dt>
                <dd className="tabular-nums">{summary.search_vectors}</dd>
              </div>
              <div>
                <dt className="text-xs text-zolo-dim">Tipos de edición</dt>
                <dd className="tabular-nums">{summary.release_types}</dd>
              </div>
              <div>
                <dt className="text-xs text-zolo-dim">Avisos nuevos</dt>
                <dd className="tabular-nums">{summary.review_items}</dd>
              </div>
              <div>
                <dt className="text-xs text-zolo-dim">Candidatos nuevos</dt>
                <dd className="tabular-nums">{summary.candidates}</dd>
              </div>
            </dl>
          </div>
        )}
        {!summary && !reconcile.isPending && (
          <p className="text-sm text-zolo-dim">
            El worker también la ejecuta al arrancar y cada hora.
          </p>
        )}
      </Card>
    </div>
  )
}
