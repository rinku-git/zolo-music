import { useState, type FormEvent } from 'react'
import { Navigate, useNavigate } from 'react-router-dom'
import { ApiError, login, useSession } from '../api'
import { Button, Field, Input } from '../ui'

export default function Login() {
  const session = useSession()
  const navigate = useNavigate()
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [totp, setTotp] = useState('')
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)

  if (session) return <Navigate to="/" replace />

  async function submit(event: FormEvent) {
    event.preventDefault()
    setBusy(true)
    setError(null)
    try {
      await login({ username: username.trim(), password, totp_code: totp.trim() })
      navigate('/', { replace: true })
    } catch (err) {
      setError(err)
      setTotp('')
    } finally {
      setBusy(false)
    }
  }

  const code = error instanceof ApiError ? error.code : undefined

  return (
    <main className="flex min-h-screen items-center justify-center px-4">
      <div className="w-full max-w-sm">
        <div className="mb-6 text-center">
          <p className="text-xs font-semibold uppercase tracking-[0.3em] text-emerald-400">
            música pura
          </p>
          <h1 className="mt-2 text-2xl font-semibold text-zinc-100">Panel de administración</h1>
          <p className="mt-1 text-sm text-zinc-500">Instancia privada · acceso con TOTP</p>
        </div>

        <form
          onSubmit={submit}
          className="space-y-4 rounded-xl border border-zinc-800 bg-zinc-900/50 p-5"
        >
          <Field label="Usuario">
            <Input
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              autoComplete="username"
              autoFocus
              required
            />
          </Field>
          <Field label="Contraseña">
            <Input
              type="password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              autoComplete="current-password"
              required
            />
          </Field>
          <Field label="Código TOTP" hint="6 dígitos de tu aplicación autenticadora.">
            <Input
              value={totp}
              onChange={(e) => setTotp(e.target.value.replace(/\D/g, '').slice(0, 6))}
              inputMode="numeric"
              autoComplete="one-time-code"
              placeholder="000000"
              className="tracking-[0.3em]"
              required
            />
          </Field>

          {error != null && (
            <p className="rounded-md border border-red-900/70 bg-red-950/30 px-3 py-2 text-sm text-red-300">
              {error instanceof ApiError ? error.message : String(error)}
              {code === 'invalid_credentials' && ' Revisa usuario y contraseña.'}
              {code === 'invalid_totp' && ' El código expiró o no coincide.'}
            </p>
          )}

          <Button type="submit" variant="primary" className="w-full" disabled={busy}>
            {busy ? 'Entrando…' : 'Entrar'}
          </Button>
        </form>

        <p className="mt-4 text-center text-xs text-zinc-600">
          Sin registro público. Las cuentas las crea un administrador.
        </p>
      </div>
    </main>
  )
}
