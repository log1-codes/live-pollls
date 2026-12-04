import { useEffect, useMemo, useState } from 'react'
import { Link, useLocation, useParams } from 'react-router-dom'
import api from '../api/client'
import { useAuth } from '../context/useAuth'

function pollShareUrl(pollId) {
  return `${window.location.origin}/polls/${pollId}`
}

export default function Poll() {
  const { id } = useParams()
  const location = useLocation()
  const { isAuthenticated } = useAuth()
  const created = Boolean(location.state?.created)

  const [poll, setPoll] = useState(location.state?.poll || null)
  const [counts, setCounts] = useState({})
  const [totalVotes, setTotalVotes] = useState(0)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [copied, setCopied] = useState(false)

  const shareUrl = useMemo(() => pollShareUrl(id), [id])

  useEffect(() => {
    let cancelled = false
    // oxlint-disable-next-line react/set-state-in-effect -- reset state when poll id changes
    setLoading(true)
    setError('')

    api
      .get(`/api/polls/${id}`)
      .then((response) => {
        if (cancelled) return
        setPoll(response.data.poll)
        setCounts(response.data.counts || {})
        setTotalVotes(response.data.totalVotes || 0)
      })
      .catch((err) => {
        if (cancelled) return
        setError(err.message || 'Unable to load this poll.')
      })
      .finally(() => {
        if (!cancelled) setLoading(false)
      })

    return () => {
      cancelled = true
    }
  }, [id])

  async function copyLink() {
    try {
      await navigator.clipboard.writeText(shareUrl)
      setCopied(true)
      setTimeout(() => setCopied(false), 2000)
    } catch {
      // Fallback for browsers/environments without clipboard permission.
      const input = document.createElement('input')
      input.value = shareUrl
      document.body.appendChild(input)
      input.select()
      document.execCommand('copy')
      document.body.removeChild(input)
      setCopied(true)
      setTimeout(() => setCopied(false), 2000)
    }
  }

  return (
    <div className="min-h-svh bg-zinc-950 text-zinc-100">
      <header className="border-b border-zinc-800/80 bg-zinc-950/80 backdrop-blur">
        <div className="mx-auto flex max-w-5xl items-center justify-between gap-4 px-4 py-4 sm:px-6">
          <Link to={isAuthenticated ? '/dashboard' : '/'} className="flex items-center gap-3">
            <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-violet-500/15 text-violet-400 ring-1 ring-violet-500/20">
              <svg aria-hidden="true" viewBox="0 0 24 24" className="h-5 w-5" fill="none" stroke="currentColor" strokeWidth="1.8">
                <path d="M4 7h16M4 12h16M4 17h10" strokeLinecap="round" />
              </svg>
            </div>
            <div>
              <p className="text-sm font-semibold text-white">Live Poll</p>
              <p className="text-xs text-zinc-500">Poll</p>
            </div>
          </Link>
          {isAuthenticated ? (
            <Link to="/dashboard" className="rounded-xl border border-zinc-700 bg-zinc-900 px-4 py-2 text-sm font-medium text-zinc-200 transition hover:bg-zinc-800">
              Dashboard
            </Link>
          ) : (
            <Link to="/login" className="rounded-xl border border-zinc-700 bg-zinc-900 px-4 py-2 text-sm font-medium text-zinc-200 transition hover:bg-zinc-800">
              Sign in
            </Link>
          )}
        </div>
      </header>

      <main className="mx-auto max-w-3xl px-4 py-8 sm:px-6 sm:py-10">
        {created ? (
          <div className="mb-6 rounded-xl border border-emerald-500/20 bg-emerald-500/10 px-4 py-3 text-sm text-emerald-300">
            Poll created. Share the link below to start collecting votes.
          </div>
        ) : null}

        {loading ? (
          <div className="flex min-h-[40vh] items-center justify-center">
            <div className="flex items-center gap-3 text-sm text-zinc-400">
              <span className="h-4 w-4 animate-spin rounded-full border-2 border-zinc-700 border-t-violet-400" />
              Loading poll...
            </div>
          </div>
        ) : error ? (
          <div className="rounded-2xl border border-red-500/20 bg-red-500/10 p-6">
            <h1 className="text-lg font-semibold text-white">Could not load poll</h1>
            <p className="mt-2 text-sm text-red-300">{error}</p>
            <Link to="/" className="mt-4 inline-block text-sm font-medium text-violet-400 hover:text-violet-300">
              Go home
            </Link>
          </div>
        ) : poll ? (
          <div className="space-y-6">
            <div>
              <div className="flex flex-wrap items-center gap-2">
                <span className={`inline-flex items-center rounded-full px-2.5 py-1 text-xs font-medium ${poll.isClosed ? 'bg-zinc-800 text-zinc-300' : 'bg-emerald-500/10 text-emerald-300 ring-1 ring-emerald-500/20'}`}>
                  {poll.isClosed ? 'Closed' : 'Live'}
                </span>
                {poll.allowMultiple ? (
                  <span className="inline-flex items-center rounded-full bg-zinc-800 px-2.5 py-1 text-xs font-medium text-zinc-300">
                    Multiple choice
                  </span>
                ) : null}
              </div>
              <h1 className="mt-4 text-3xl font-semibold tracking-tight text-white">{poll.question}</h1>
              <p className="mt-2 text-sm text-zinc-400">
                {totalVotes} {totalVotes === 1 ? 'vote' : 'votes'} so far
                {poll.expiresAt ? ` · Expires ${new Date(poll.expiresAt).toLocaleString()}` : ''}
              </p>
            </div>

            <section className="rounded-2xl border border-zinc-800/80 bg-zinc-900/50 p-6">
              <h2 className="text-sm font-medium text-zinc-200">Share this poll</h2>
              <p className="mt-1 text-xs text-zinc-500">Anyone with this link can open the poll.</p>
              <div className="mt-4 flex flex-col gap-3 sm:flex-row">
                <input
                  type="text"
                  readOnly
                  value={shareUrl}
                  className="w-full rounded-xl border border-zinc-700 bg-zinc-950/60 px-4 py-3 text-sm text-zinc-200 outline-none"
                  aria-label="Shareable poll link"
                />
                <button
                  type="button"
                  onClick={copyLink}
                  className="inline-flex items-center justify-center rounded-xl bg-violet-500 px-4 py-3 text-sm font-semibold text-white transition hover:bg-violet-400 sm:shrink-0"
                >
                  {copied ? 'Copied!' : 'Copy link'}
                </button>
              </div>
            </section>

            <section className="rounded-2xl border border-zinc-800/80 bg-zinc-900/50 p-6">
              <div className="flex items-center justify-between gap-4">
                <h2 className="text-sm font-medium text-zinc-200">Results</h2>
                <span className="text-xs text-zinc-500">Live voting UI comes next</span>
              </div>
              <div className="mt-4 space-y-4">
                {(poll.options || []).map((option) => {
                  const count = counts[option.id] || 0
                  const percent = totalVotes > 0 ? Math.round((count / totalVotes) * 100) : 0
                  return (
                    <div key={option.id}>
                      <div className="mb-2 flex items-center justify-between gap-4 text-sm">
                        <span className="text-zinc-200">{option.text}</span>
                        <span className="shrink-0 text-zinc-400">{count} · {percent}%</span>
                      </div>
                      <div className="h-2.5 overflow-hidden rounded-full bg-zinc-800">
                        <div className="h-full rounded-full bg-violet-500 transition-all" style={{ width: `${percent}%` }} />
                      </div>
                    </div>
                  )
                })}
              </div>
            </section>
          </div>
        ) : null}
      </main>
    </div>
  )
}
