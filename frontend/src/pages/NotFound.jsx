import { Link } from 'react-router-dom'

export default function NotFound() {
  return (
    <div className="flex min-h-svh items-center justify-center bg-zinc-950 px-4 text-zinc-100">
      <div className="w-full max-w-md text-center">
        <p className="text-sm font-medium text-violet-400">404</p>
        <h1 className="mt-3 text-3xl font-semibold tracking-tight text-white">Page not found</h1>
        <p className="mt-3 text-sm text-zinc-400">
          The page you’re looking for doesn’t exist or may have been moved.
        </p>
        <div className="mt-6 flex items-center justify-center gap-3">
          <Link
            to="/"
            className="inline-flex items-center justify-center rounded-xl bg-violet-500 px-4 py-2.5 text-sm font-semibold text-white transition hover:bg-violet-400"
          >
            Go home
          </Link>
          <Link
            to="/dashboard"
            className="inline-flex items-center justify-center rounded-xl border border-zinc-700 bg-zinc-900 px-4 py-2.5 text-sm font-medium text-zinc-200 transition hover:bg-zinc-800"
          >
            Dashboard
          </Link>
        </div>
      </div>
    </div>
  )
}
