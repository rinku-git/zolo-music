import { useState, type FormEvent } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from 'react-router-dom'
import { api, useSession, type CreatedUser, type Role, type User } from '../api'
import { formatDate } from '../format'
import {
  Badge,
  Button,
  Card,
  Dialog,
  Empty,
  ErrorBox,
  Field,
  Input,
  Select,
  Spinner,
} from '../ui'

function CopyButton({ value }: { value: string }) {
  const [copied, setCopied] = useState(false)
  return (
    <Button
      variant="ghost"
      onClick={() => {
        void navigator.clipboard.writeText(value).then(() => {
          setCopied(true)
          window.setTimeout(() => setCopied(false), 1500)
        })
      }}
    >
      {copied ? 'Copiado' : 'Copiar'}
    </Button>
  )
}

function SecretRow({ label, value }: { label: string; value?: string }) {
  if (!value) return null
  return (
    <div className="flex items-start justify-between gap-3 rounded-md border border-zolo-outline/60 bg-zolo-graphite p-3">
      <div className="min-w-0">
        <p className="text-xs font-medium text-zolo-dim">{label}</p>
        <p className="break-all font-mono text-xs text-zolo-text">{value}</p>
      </div>
      <CopyButton value={value} />
    </div>
  )
}

function SecretsDialog({ result, onClose }: { result: CreatedUser | null; onClose: () => void }) {
  return (
    <Dialog open={result != null} title="Guarda estos datos ahora" onClose={onClose}>
      <div className="space-y-3">
        <p className="text-sm text-orange-300">
          Los secretos se muestran una sola vez. Compártelos por un canal seguro.
        </p>
        {result && <SecretRow label="Usuario" value={result.user.username} />}
        <SecretRow label="Contraseña temporal" value={result?.temporary_password} />
        <SecretRow label="Secreto TOTP" value={result?.totp_secret} />
        <SecretRow label="URI para el autenticador" value={result?.totp_url} />
        <div className="flex justify-end pt-2">
          <Button variant="primary" onClick={onClose}>
            Listo
          </Button>
        </div>
      </div>
    </Dialog>
  )
}

function SessionsDialog({ user, onClose }: { user: User | null; onClose: () => void }) {
  const queryClient = useQueryClient()
  const sessions = useQuery({
    queryKey: ['sessions', user?.id],
    queryFn: () => api.sessions(user!.id),
    enabled: user != null,
  })
  const revoke = useMutation({
    mutationFn: (id: string) => api.revokeSession(id),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['sessions', user?.id] })
    },
  })

  return (
    <Dialog open={user != null} title={`Sesiones de ${user?.username ?? ''}`} onClose={onClose}>
      {sessions.isPending && <Spinner />}
      <ErrorBox error={sessions.error ?? revoke.error} />
      {sessions.data && sessions.data.sessions.length === 0 && (
        <Empty>Sin sesiones registradas.</Empty>
      )}
      {sessions.data && sessions.data.sessions.length > 0 && (
        <ul className="divide-y divide-zolo-outline/50">
          {sessions.data.sessions.map((session) => (
            <li key={session.id} className="flex items-start justify-between gap-3 py-3">
              <div className="min-w-0 text-sm">
                <p className="text-zolo-text">
                  {session.device_name || 'Dispositivo sin nombre'}
                  {session.platform ? ` · ${session.platform}` : ''}
                </p>
                <p className="text-xs text-zolo-dim">
                  Creada {formatDate(session.created_at)} · vista {formatDate(session.last_seen)}
                </p>
                <p className="text-xs text-zolo-dim">Expira {formatDate(session.expires_at)}</p>
                {session.revoked_at && (
                  <p className="text-xs text-zolo-error">Revocada {formatDate(session.revoked_at)}</p>
                )}
              </div>
              {!session.revoked_at && (
                <Button
                  variant="danger"
                  onClick={() => revoke.mutate(session.id)}
                  disabled={revoke.isPending}
                >
                  Revocar
                </Button>
              )}
            </li>
          ))}
        </ul>
      )}
    </Dialog>
  )
}

export default function Users() {
  const session = useSession()
  const queryClient = useQueryClient()
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [role, setRole] = useState<Role>('listener')
  const [secrets, setSecrets] = useState<CreatedUser | null>(null)
  const [sessionsUser, setSessionsUser] = useState<User | null>(null)

  const users = useQuery({ queryKey: ['users'], queryFn: api.users })

  const invalidate = () => {
    void queryClient.invalidateQueries({ queryKey: ['users'] })
    void queryClient.invalidateQueries({ queryKey: ['stats'] })
  }

  const create = useMutation({
    mutationFn: () => api.createUser({ username: username.trim(), password, role }),
    onSuccess: (result) => {
      setSecrets(result)
      setUsername('')
      setPassword('')
      setRole('listener')
      invalidate()
    },
  })

  const update = useMutation({
    mutationFn: (input: { id: string; body: Parameters<typeof api.updateUser>[1] }) =>
      api.updateUser(input.id, input.body),
    onSuccess: (result) => {
      if (result.temporary_password || result.totp_secret) setSecrets(result)
      invalidate()
    },
  })

  const resetTOTP = useMutation({
    mutationFn: (id: string) => api.resetUserTOTP(id),
    onSuccess: (result) => {
      setSecrets(result)
      invalidate()
    },
  })

  function submit(event: FormEvent) {
    event.preventDefault()
    create.mutate()
  }

  return (
    <div className="space-y-4">
      <div>
        <h1 className="text-xl font-semibold text-zolo-text">Usuarios</h1>
        <p className="text-sm text-zolo-dim">
          Cuentas privadas de la instancia. Los administradores requieren TOTP.
        </p>
      </div>

      <Card
        title="Nueva cuenta"
        description="Si dejas la contraseña vacía se genera una temporal."
      >
        <form onSubmit={submit} className="grid gap-3 md:grid-cols-[1.2fr_1.2fr_0.8fr_auto]">
          <Field label="Usuario">
            <Input
              value={username}
              onChange={(event) => setUsername(event.target.value)}
              autoComplete="off"
              required
            />
          </Field>
          <Field label="Contraseña">
            <Input
              type="text"
              value={password}
              onChange={(event) => setPassword(event.target.value)}
              autoComplete="new-password"
              placeholder="(generar)"
            />
          </Field>
          <Field label="Rol">
            <Select value={role} onChange={(event) => setRole(event.target.value as Role)}>
              <option value="listener">listener</option>
              <option value="admin">admin</option>
            </Select>
          </Field>
          <div className="flex items-end">
            <Button type="submit" variant="primary" disabled={create.isPending}>
              {create.isPending ? 'Creando…' : 'Crear'}
            </Button>
          </div>
        </form>
        <div className="mt-3">
          <ErrorBox error={create.error} />
        </div>
      </Card>

      <Card
        title="Cuentas"
        description="Desactivar revoca el acceso; las sesiones existentes pueden revocarse aparte."
      >
        {users.isPending && <Spinner />}
        <ErrorBox error={users.error ?? update.error ?? resetTOTP.error} />
        {users.data && users.data.users.length === 0 && <Empty>Sin usuarios.</Empty>}
        {users.data && users.data.users.length > 0 && (
          <div className="overflow-x-auto">
            <table className="w-full min-w-[720px] text-left text-sm">
              <thead className="text-xs uppercase tracking-wide text-zolo-dim">
                <tr>
                  <th className="py-2 pr-3 font-medium">Usuario</th>
                  <th className="py-2 pr-3 font-medium">Rol</th>
                  <th className="py-2 pr-3 font-medium">Estado</th>
                  <th className="py-2 pr-3 font-medium">Creado</th>
                  <th className="py-2 text-right font-medium">Acciones</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-zolo-outline/50">
                {users.data.users.map((user) => {
                  const self = user.id === session?.user.id
                  return (
                    <tr key={user.id} className="align-top">
                      <td className="py-3 pr-3">
                        <p className="font-medium text-zolo-text">{user.username}</p>
                        {self && <p className="text-[11px] text-zolo-gold">tu cuenta</p>}
                      </td>
                      <td className="py-3 pr-3">
                        <Badge tone={user.role === 'admin' ? 'emerald' : 'zinc'}>{user.role}</Badge>
                      </td>
                      <td className="py-3 pr-3">
                        <div className="flex flex-wrap gap-1">
                          <Badge tone={user.disabled ? 'red' : 'emerald'}>
                            {user.disabled ? 'desactivada' : 'activa'}
                          </Badge>
                          <Badge tone={user.totp_enabled ? 'sky' : 'amber'}>
                            {user.totp_enabled ? 'totp' : 'sin totp'}
                          </Badge>
                        </div>
                      </td>
                      <td className="py-3 pr-3 text-xs text-zolo-dim">{formatDate(user.created_at)}</td>
                      <td className="py-3">
                        <div className="flex flex-wrap justify-end gap-2">
                          <Button
                            onClick={() =>
                              update.mutate({ id: user.id, body: { disabled: !user.disabled } })
                            }
                            disabled={update.isPending || self}
                            title={self ? 'No puedes desactivar tu cuenta' : undefined}
                          >
                            {user.disabled ? 'Activar' : 'Desactivar'}
                          </Button>
                          <Button
                            onClick={() =>
                              update.mutate({ id: user.id, body: { reset_password: true } })
                            }
                            disabled={update.isPending}
                          >
                            Reset clave
                          </Button>
                          <Button
                            onClick={() => resetTOTP.mutate(user.id)}
                            disabled={resetTOTP.isPending || self}
                            title={self ? 'Usa el CLI para tu propio TOTP' : undefined}
                          >
                            Reset TOTP
                          </Button>
                          <Button variant="ghost" onClick={() => setSessionsUser(user)}>
                            Sesiones
                          </Button>
                        </div>
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        )}
        <p className="mt-3 text-xs text-zolo-dim">
          ¿Necesitas revisar la biblioteca? <Link className="text-zolo-gold" to="/review">Cola de revisión</Link>{' '}
          · <Link className="text-zolo-gold" to="/candidates">duplicados</Link>.
        </p>
      </Card>

      <SecretsDialog result={secrets} onClose={() => setSecrets(null)} />
      <SessionsDialog user={sessionsUser} onClose={() => setSessionsUser(null)} />
    </div>
  )
}
