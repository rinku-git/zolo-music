import { useState, type FormEvent } from 'react'
import { Navigate, useNavigate } from 'react-router-dom'
import { ApiError, login, useSession } from '../api'
import { ZoloMark, ZoloWordmark } from '../Brand'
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
    <main className="relative flex min-h-screen items-center justify-center overflow-hidden px-4">
      <div
        aria-hidden
        className="pointer-events-none absolute left-1/2 top-[-18%] h-[560px] w-[560px] -translate-x-1/2 rounded-full bg-[radial-gradient(circle,rgba(255,215,0,0.16)_0%,rgba(255,215,0,0.04)_45%,transparent_70%)]"
      />
      <div className="relative w-full max-w-sm">
        <div className="mb-8 flex flex-col items-center text-center">
          <ZoloMark size="lg" glow />
          <p className="mt-5 text-3xl leading-none">
            <ZoloWordmark className="text-4xl" />
          </p>
          <h1 className="mt-4 text-xl font-semibold text-zolo-text">Bienvenido</h1>
          <p className="mt-1 text-sm text-zolo-muted">Tu música, sin límites.</p>
          <p className="mt-4 text-[11px] font-medium uppercase tracking-[0.3em] text-zolo-gold">
            Panel de administración
          </p>
        </div>

        <form
          onSubmit={submit}
          className="space-y-4 rounded-2xl border border-zolo-outline/60 bg-zolo-surface p-5 shadow-[0_24px_60px_-32px_rgba(0,0,0,0.9)]"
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
            <p className="rounded-md border border-zolo-error/40 bg-zolo-error/10 px-3 py-2 text-sm text-zolo-error">
              {error instanceof ApiError ? error.message : String(error)}
              {code === 'invalid_credentials' && ' Revisa usuario y contraseña.'}
              {code === 'invalid_totp' && ' El código expiró o no coincide.'}
            </p>
          )}

          <Button type="submit" variant="primary" className="w-full" disabled={busy}>
            {busy ? 'Entrando…' : 'Entrar'}
          </Button>
        </form>

        <p className="mt-4 text-center text-xs text-zolo-dim">
          Instancia privada · acceso con TOTP. Las cuentas las crea un administrador.
        </p>
      </div>
    </main>
  )
}
