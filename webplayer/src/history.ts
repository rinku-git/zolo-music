import { api } from './api'

interface PendingPlay {
  recording_id: string
  played_at: string
  ms_played: number
  completed: boolean
  client_event_id: string
}

const KEY = 'zolo.player.pending-history'

function read(): PendingPlay[] {
  try { return JSON.parse(localStorage.getItem(KEY) ?? '[]') as PendingPlay[] } catch { return [] }
}

function write(items: PendingPlay[]) {
  localStorage.setItem(KEY, JSON.stringify(items.slice(-500)))
}

export function queuePlay(recordingId: string, playedAt: Date, msPlayed: number, completed: boolean) {
  const event: PendingPlay = {
    recording_id: recordingId,
    played_at: playedAt.toISOString(),
    ms_played: Math.max(0, Math.round(msPlayed)),
    completed,
    client_event_id: crypto.randomUUID(),
  }
  const items = read()
  items.push(event)
  write(items)
  void flushHistory()
}

export async function flushHistory() {
  const items = read()
  if (!items.length) return
  try {
    await api.recordPlay(items.map(({ client_event_id, ...event }) => ({ ...event, client_event_id })))
    write([])
  } catch {
    // Conserva los eventos para el siguiente intento.
  }
}
