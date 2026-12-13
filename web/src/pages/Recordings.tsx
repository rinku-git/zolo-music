import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, type BulkEditRequest } from '../api'
import { Button, Card, ErrorBox, Field, Input, Notice, Select, Spinner } from '../ui'

type FilterMode = 'artist' | 'release'

export default function Recordings() {
  const queryClient = useQueryClient()
  const [mode, setMode] = useState<FilterMode>('artist')
  const [selected, setSelected] = useState('')
  const [manualID, setManualID] = useState('')
  const [composer, setComposer] = useState('')
  const [clearComposer, setClearComposer] = useState(false)
  const [genreID, setGenreID] = useState('')
  const [result, setResult] = useState<number | null>(null)

  const artists = useQuery({ queryKey: ['artists'], queryFn: () => api.artists({ limit: 200 }) })
  const releases = useQuery({ queryKey: ['releases'], queryFn: () => api.releases({ limit: 200 }) })

  const bulkEdit = useMutation({
    mutationFn: (body: BulkEditRequest) => api.bulkEditRecordings(body),
    onSuccess: (data) => {
      setResult(data.updated)
      void queryClient.invalidateQueries({ queryKey: ['stats'] })
      void queryClient.invalidateQueries({ queryKey: ['review'] })
    },
  })

  const targetID = manualID.trim() || selected

  function submit() {
    const set: BulkEditRequest['set'] = {}
    if (clearComposer) set.composer = ''
    else if (composer.trim()) set.composer = composer.trim()
    if (genreID.trim()) set.genre_id = genreID.trim()
    if (!targetID || Object.keys(set).length === 0) return

    setResult(null)
    bulkEdit.mutate({
      filter: mode === 'artist' ? { artist_id: targetID } : { release_id: targetID },
      set,
    })
  }

  const canSubmit =
    targetID !== '' && (clearComposer || composer.trim() !== '' || genreID.trim() !== '')

  return (
    <div className="space-y-4">
      <div>
        <h1 className="text-xl font-semibold text-zinc-100">Edición masiva de grabaciones</h1>
        <p className="text-sm text-zinc-500">
          Aplica compositor o género a todas las grabaciones de un artista o edición. Los
          cambios se guardan como overrides para sobrevivir a futuros re-scans.
        </p>
      </div>

      {artists.isPending && <Spinner />}
      <ErrorBox error={artists.error ?? releases.error} />

      <Card title="Selección" description="Máximo 5000 grabaciones por operación.">
        <div className="space-y-4">
          <div className="flex flex-wrap gap-4 text-sm">
            {(['artist', 'release'] as const).map((value) => (
              <label key={value} className="flex items-center gap-2 text-zinc-300">
                <input
                  type="radio"
                  name="mode"
                  checked={mode === value}
                  onChange={() => {
                    setMode(value)
                    setSelected('')
                  }}
                  className="accent-emerald-500"
                />
                {value === 'artist' ? 'Por artista' : 'Por edición'}
              </label>
            ))}
          </div>

          <div className="grid gap-3 md:grid-cols-2">
            {mode === 'artist' ? (
              <Field label="Artista" hint={`${artists.data?.artists.length ?? 0} cargados`}>
                <Select value={selected} onChange={(event) => setSelected(event.target.value)}>
                  <option value="">Elegir artista…</option>
                  {artists.data?.artists.map((artist) => (
                    <option key={artist.id} value={artist.id}>
                      {artist.name} ({artist.release_count})
                    </option>
                  ))}
                </Select>
              </Field>
            ) : (
              <Field label="Edición" hint={`${releases.data?.releases.length ?? 0} cargadas`}>
                <Select value={selected} onChange={(event) => setSelected(event.target.value)}>
                  <option value="">Elegir edición…</option>
                  {releases.data?.releases.map((release) => (
                    <option key={release.id} value={release.id}>
                      {release.album_artist?.name ? `${release.album_artist.name} — ` : ''}
                      {release.title}
                    </option>
                  ))}
                </Select>
              </Field>
            )}
            <Field
              label="…o pega el UUID"
              hint="Útil cuando el artista o la edición no está entre los primeros 200."
            >
              <Input
                value={manualID}
                onChange={(event) => setManualID(event.target.value)}
                placeholder="00000000-0000-0000-0000-000000000000"
                className="font-mono text-xs"
              />
            </Field>
          </div>

          <div className="grid gap-3 md:grid-cols-2">
            <Field
              label="Compositor"
              hint="Se normaliza igual que en la ingesta."
            >
              <Input
                value={composer}
                onChange={(event) => setComposer(event.target.value)}
                disabled={clearComposer}
                placeholder="Nombre del compositor"
              />
            </Field>
            <Field
              label="Género (UUID)"
              hint="Aún no existe un listado público de géneros; pega el UUID."
            >
              <Input
                value={genreID}
                onChange={(event) => setGenreID(event.target.value)}
                placeholder="UUID del género"
                className="font-mono text-xs"
              />
            </Field>
          </div>

          <label className="flex items-center gap-2 text-sm text-zinc-300">
            <input
              type="checkbox"
              checked={clearComposer}
              onChange={(event) => setClearComposer(event.target.checked)}
              className="accent-emerald-500"
            />
            Vaciar el compositor en las grabaciones seleccionadas
          </label>

          <div className="flex items-center gap-3">
            <Button variant="primary" onClick={submit} disabled={!canSubmit || bulkEdit.isPending}>
              {bulkEdit.isPending ? 'Aplicando…' : 'Aplicar cambios'}
            </Button>
            {result != null && <span className="text-sm text-emerald-400">{result} grabaciones actualizadas</span>}
          </div>

          <ErrorBox error={bulkEdit.error} />
          {result != null && (
            <Notice>
              Los campos quedaron registrados en <code>recording_overrides</code>.
            </Notice>
          )}
        </div>
      </Card>
    </div>
  )
}
