import { useState, type FormEvent } from 'react'
import { Navigate, useNavigate } from 'react-router-dom'
import { ApiError, login, useSession } from '../api'
import { Logo } from '../Brand'

export default function Login() {
  const session = useSession(); const navigate = useNavigate()
  const [username, setUsername] = useState(''); const [password, setPassword] = useState('')
  const [error, setError] = useState<unknown>(); const [busy, setBusy] = useState(false)
  if (session) return <Navigate to="/" replace />
  async function submit(event: FormEvent) { event.preventDefault(); setBusy(true); setError(undefined); try { await login({ username: username.trim(), password }); navigate('/', { replace: true }) } catch (err) { setError(err) } finally { setBusy(false) } }
  return <main className="relative flex min-h-screen items-center justify-center overflow-hidden px-5">
    <div className="absolute left-1/2 top-[-220px] h-[620px] w-[620px] -translate-x-1/2 rounded-full bg-[radial-gradient(circle,rgba(255,215,0,.16),rgba(255,215,0,.04)_38%,transparent_68%)]" />
    <div className="relative w-full max-w-[380px]">
      <div className="mb-8 flex flex-col items-center"><Logo /><p className="mt-6 text-2xl font-bold">Tu música. Sin distracciones.</p><p className="mt-2 text-sm text-zolo-muted">Acceso privado para oyentes</p></div>
      <form onSubmit={submit} className="rounded-2xl border border-white/8 bg-zolo-panel/95 p-6 shadow-[0_30px_80px_-35px_rgba(0,0,0,.9)] backdrop-blur">
        <label className="block"><span className="mb-2 block text-xs font-semibold uppercase tracking-wider text-zolo-muted">Usuario</span><input value={username} onChange={(e) => setUsername(e.target.value)} autoComplete="username" autoFocus required className="h-12 w-full rounded-xl border border-white/10 bg-zolo-black px-4 outline-none transition focus:border-zolo-gold/70" /></label>
        <label className="mt-4 block"><span className="mb-2 block text-xs font-semibold uppercase tracking-wider text-zolo-muted">Contraseña</span><input type="password" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="current-password" required className="h-12 w-full rounded-xl border border-white/10 bg-zolo-black px-4 outline-none transition focus:border-zolo-gold/70" /></label>
        {error != null && <p className="mt-4 rounded-lg border border-zolo-error/30 bg-zolo-error/10 px-3 py-2.5 text-sm text-zolo-error">{error instanceof ApiError ? error.message : 'No se pudo iniciar sesión.'}</p>}
        <button type="submit" disabled={busy} className="mt-5 h-12 w-full rounded-full bg-zolo-gold text-sm font-extrabold text-black transition hover:bg-zolo-gold-bright disabled:opacity-60">{busy ? 'Entrando…' : 'Entrar a Zolo'}</button>
      </form>
    </div>
  </main>
}
