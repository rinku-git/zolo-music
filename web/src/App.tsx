import { useState, type ReactNode } from 'react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { BrowserRouter, Navigate, NavLink, Route, Routes } from 'react-router-dom'
import { logout, useSession } from './api'
import { ZoloMark, ZoloWordmark } from './Brand'
import { Button } from './ui'
import Login from './pages/Login'
import Dashboard from './pages/Dashboard'
import Upload from './pages/Upload'
import Library from './pages/Library'
import ReviewQueue from './pages/ReviewQueue'
import Candidates from './pages/Candidates'
import Recordings from './pages/Recordings'
import Users from './pages/Users'

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      retry: 1,
      refetchOnWindowFocus: false,
      staleTime: 15_000,
    },
  },
})

// En producción Vite compila con base /admin/; en desarrollo la raíz es /.
const basename = import.meta.env.BASE_URL.replace(/\/$/, '')

const navItems = [
  { to: '/', label: 'Resumen', end: true },
  { to: '/library', label: 'Biblioteca' },
  { to: '/upload', label: 'Subir música' },
  { to: '/review', label: 'Cola de revisión' },
  { to: '/candidates', label: 'Duplicados' },
  { to: '/recordings', label: 'Edición masiva' },
  { to: '/users', label: 'Usuarios' },
]

function Layout({ children }: { children: ReactNode }) {
  const session = useSession()
  const [leaving, setLeaving] = useState(false)

  return (
    <div className="mx-auto flex min-h-screen w-full max-w-[1400px] flex-col md:flex-row">
      <aside className="border-b border-zolo-outline/60 bg-zolo-surface/40 md:flex md:w-60 md:shrink-0 md:flex-col md:border-b-0 md:border-r">
        <div className="flex items-center gap-3 px-4 py-4">
          <ZoloMark size="sm" />
          <div>
            <p className="text-xl leading-none">
              <ZoloWordmark />
            </p>
            <p className="mt-1 text-[11px] uppercase tracking-[0.22em] text-zolo-dim">
              Administración
            </p>
          </div>
        </div>
        <nav className="flex gap-1 overflow-x-auto px-2 pb-3 md:flex-col md:overflow-visible md:pb-0">
          {navItems.map((item) => (
            <NavLink
              key={item.to}
              to={item.to}
              end={item.end}
              className={({ isActive }) =>
                `whitespace-nowrap rounded-md border-l-2 px-3 py-2 text-sm transition ${
                  isActive
                    ? 'border-zolo-gold bg-zolo-surface-variant font-medium text-zolo-gold'
                    : 'border-transparent text-zolo-muted hover:bg-zolo-surface hover:text-zolo-text'
                }`
              }
            >
              {item.label}
            </NavLink>
          ))}
        </nav>
        <div className="mt-auto hidden border-t border-zolo-outline/60 px-4 py-3 text-[11px] text-zolo-dim md:block">
          Instancia privada · panel 0.5.1
        </div>
      </aside>

      <div className="flex min-w-0 flex-1 flex-col">
        <header className="flex items-center justify-between gap-3 border-b border-zolo-outline/60 px-4 py-3">
          <div className="flex items-center gap-2 text-sm text-zolo-muted">
            <span className="h-1.5 w-1.5 rounded-full bg-zolo-gold" aria-hidden />
            {session?.user.username}
            {session?.user.role === 'admin' && (
              <span className="rounded-full border border-zolo-gold/40 bg-zolo-gold/10 px-2 py-0.5 text-[10px] font-medium uppercase tracking-wide text-zolo-gold">
                admin
              </span>
            )}
          </div>
          <Button
            variant="ghost"
            disabled={leaving}
            onClick={() => {
              setLeaving(true)
              void logout().finally(() => setLeaving(false))
            }}
          >
            {leaving ? 'Saliendo…' : 'Salir'}
          </Button>
        </header>
        <main className="flex-1 p-4 sm:p-6">{children}</main>
      </div>
    </div>
  )
}

function Protected({ children }: { children: ReactNode }) {
  const session = useSession()
  if (!session) return <Navigate to="/login" replace />
  return <Layout>{children}</Layout>
}

export default function App() {
  return (
    <QueryClientProvider client={queryClient}>
      <BrowserRouter basename={basename || undefined}>
        <Routes>
          <Route path="/login" element={<Login />} />
          <Route
            path="/"
            element={
              <Protected>
                <Dashboard />
              </Protected>
            }
          />
          <Route
            path="/library"
            element={
              <Protected>
                <Library />
              </Protected>
            }
          />
          <Route
            path="/upload"
            element={
              <Protected>
                <Upload />
              </Protected>
            }
          />
          <Route
            path="/review"
            element={
              <Protected>
                <ReviewQueue />
              </Protected>
            }
          />
          <Route
            path="/candidates"
            element={
              <Protected>
                <Candidates />
              </Protected>
            }
          />
          <Route
            path="/recordings"
            element={
              <Protected>
                <Recordings />
              </Protected>
            }
          />
          <Route
            path="/users"
            element={
              <Protected>
                <Users />
              </Protected>
            }
          />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </BrowserRouter>
    </QueryClientProvider>
  )
}
