import { useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import api from '../api/client'
import { useAuth } from '../context/useAuth'
import { useToast } from '../hooks/useToast'

function pollShareUrl(pollId) {
  return `${window.location.origin}/poll/${pollId}`
}

function formatDate(value) {
  if (!value) return '—'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return '—'
  return date.toLocaleDateString(undefined, { month: 'short', day: 'numeric', year: 'numeric' })
}

export default function Dashboard() {
  const { user, logout } = useAuth()
  const { showToast } = useToast()
  const [polls, setPolls] = useState([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [actionError, setActionError] = useState('')
  const [busyId, setBusyId] = useState(null)
  const [copiedId, setCopiedId] = useState(null)

  useEffect(() => {
    let cancelled = false
    // oxlint-disable-next-line react/set-state-in-effect -- load polls on mount
    setLoading(true)
    setError('')

    api
      .get('/api/polls/mine')
      .then((response) => {
        if (!cancelled) setPolls(response.data.polls || [])
      })
      .catch((err) => {
        if (!cancelled) setError(err.message || 'Unable to load your polls.')
      })
      .finally(() => {
        if (!cancelled) setLoading(false)
      })

    return () => {
      cancelled = true
    }
  }, [])

  const stats = useMemo(() => {
    const totalVotes = polls.reduce((sum, poll) => sum + (poll.totalVotes || 0), 0)
    const activePolls = polls.filter((poll) => !poll.isClosed).length
    return { totalPolls: polls.length, totalVotes, activePolls }
  }, [polls])

  async function copyLink(pollId) {
    setActionError('')
    const url = pollShareUrl(pollId)
    try {
      await navigator.clipboard.writeText(url)
      setCopiedId(pollId)
      showToast('Poll link copied.', 'success')
      setTimeout(() => setCopiedId((current) => (current === pollId ? null : current)), 2000)
    } catch {
      const input = document.createElement('input')
      input.value = url
      document.body.appendChild(input)
      input.select()
      document.execCommand('copy')
      document.body.removeChild(input)
      setCopiedId(pollId)
      showToast('Poll link copied.', 'success')
      setTimeout(() => setCopiedId((current) => (current === pollId ? null : current)), 2000)
    }
  }

  async function closePoll(pollId) {
    setActionError('')
    setBusyId(pollId)
    try {
      const response = await api.patch(`/api/polls/${pollId}/close`)
      const updated = response.data.poll
      setPolls((current) =>
        current.map((poll) => (poll.id === pollId ? { ...poll, ...updated, isClosed: true } : poll)),
      )
      showToast('Poll closed.', 'success')
    } catch (err) {
      const message = err.message || 'Unable to close poll.'
      setActionError(message)
      showToast(message, 'error')
    } finally {
      setBusyId(null)
    }
  }

  async function deletePoll(pollId) {
    const confirmed = window.confirm('Delete this poll? This will remove it and its vote counts.')
    if (!confirmed) return

    setActionError('')
    setBusyId(pollId)
    try {
      await api.delete(`/api/polls/${pollId}`)
      setPolls((current) => current.filter((poll) => poll.id !== pollId))
      showToast('Poll deleted.', 'success')
    } catch (err) {
      const message = err.message || 'Unable to delete poll.'
      setActionError(message)
      showToast(message, 'error')
    } finally {
      setBusyId(null)
    }
  }

  return (
    <div className="min-h-svh bg-zinc-950 text-zinc-100">
      <header className="border-b border-zinc-800/80 bg-zinc-950/80 backdrop-blur">
        <div className="mx-auto flex max-w-6xl items-center justify-between gap-4 px-4 py-4 sm:px-6">
          <div className="flex items-center gap-3">
            <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-violet-500/15 text-violet-400 ring-1 ring-violet-500/20">
              <svg aria-hidden="true" viewBox="0 0 24 24" className="h-5 w-5" fill="none" stroke="currentColor" strokeWidth="1.8">
                <path d="M4 7h16M4 12h16M4 17h10" strokeLinecap="round" />
              </svg>
            </div>
            <div>
              <p className="text-sm font-semibold text-white">Live Poll</p>
              <p className="text-xs text-zinc-500">Dashboard</p>
            </div>
          </div>

          <div className="flex items-center gap-3">
            <div className="hidden text-right sm:block">
              <p className="text-sm font-medium text-zinc-200">{user?.name}</p>
              <p className="text-xs text-zinc-500">{user?.email}</p>
            </div>
            <button
              type="button"
              onClick={logout}
              className="rounded-xl border border-zinc-700 bg-zinc-900 px-4 py-2 text-sm font-medium text-zinc-200 transition hover:border-zinc-600 hover:bg-zinc-800"
            >
              Log out
            </button>
          </div>
        </div>
      </header>

      <main className="mx-auto max-w-6xl px-4 py-8 sm:px-6 sm:py-10">
        <div className="mb-8 flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
          <div>
            <p className="text-sm font-medium text-violet-400">Welcome back</p>
            <h1 className="mt-2 text-3xl font-semibold tracking-tight text-white">
              {user?.name ? `Hi, ${user.name.split(' ')[0]}` : 'Your dashboard'}
            </h1>
            <p className="mt-2 max-w-2xl text-sm text-zinc-400">
              Create polls, share them with your audience, and track votes as they come in.
            </p>
          </div>
          <Link
            to="/polls/new"
            className="inline-flex items-center justify-center rounded-xl bg-violet-500 px-5 py-3 text-sm font-semibold text-white transition hover:bg-violet-400"
          >
            Create poll
          </Link>
        </div>

        <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
          <StatCard label="Your polls" value={loading ? '—' : stats.totalPolls} description="Polls you've created." />
          <StatCard label="Total votes" value={loading ? '—' : stats.totalVotes} description="Votes across all your polls." />
          <StatCard label="Active polls" value={loading ? '—' : stats.activePolls} description="Open polls accepting responses." />
        </div>

        <section className="mt-8 rounded-2xl border border-zinc-800/80 bg-zinc-900/50">
          <div className="flex items-center justify-between gap-4 border-b border-zinc-800/80 px-6 py-5">
            <div>
              <h2 className="text-lg font-semibold text-white">Your polls</h2>
              <p className="mt-1 text-sm text-zinc-400">Manage, share, and review your polls.</p>
            </div>
          </div>

          {actionError ? (
            <div className="mx-6 mt-5 rounded-xl border border-red-500/20 bg-red-500/10 px-4 py-3 text-sm text-red-300" role="alert">
              {actionError}
            </div>
          ) : null}

          {loading ? (
            <div className="divide-y divide-zinc-800/80 animate-pulse">
              {[1, 2, 3].map((item) => (
                <div key={item} className="px-6 py-5">
                  <div className="flex gap-2">
                    <div className="h-6 w-16 rounded-full bg-zinc-800" />
                    <div className="h-6 w-24 rounded-full bg-zinc-800" />
                  </div>
                  <div className="mt-4 h-5 w-2/3 rounded bg-zinc-800" />
                  <div className="mt-3 h-4 w-48 rounded bg-zinc-800/80" />
                  <div className="mt-4 flex gap-2">
                    <div className="h-9 w-24 rounded-lg bg-zinc-800" />
                    <div className="h-9 w-16 rounded-lg bg-zinc-800" />
                    <div className="h-9 w-16 rounded-lg bg-zinc-800" />
                  </div>
                </div>
              ))}
            </div>
          ) : error ? (
            <div className="px-6 py-10">
              <div className="rounded-xl border border-red-500/20 bg-red-500/10 px-4 py-3 text-sm text-red-300" role="alert">
                {error}
              </div>
            </div>
          ) : polls.length === 0 ? (
            <div className="px-6 py-14 text-center">
              <div className="mx-auto flex h-12 w-12 items-center justify-center rounded-2xl bg-zinc-800 text-zinc-400">
                <svg aria-hidden="true" viewBox="0 0 24 24" className="h-6 w-6" fill="none" stroke="currentColor" strokeWidth="1.8">
                  <path d="M8 10h8M8 14h5M5 4h14v16H5z" strokeLinecap="round" />
                </svg>
              </div>
              <h3 className="mt-4 text-lg font-semibold text-white">No polls yet</h3>
              <p className="mt-2 text-sm text-zinc-400">Create your first poll and share a live link with your audience.</p>
              <Link to="/polls/new" className="mt-6 inline-flex items-center justify-center rounded-xl bg-violet-500 px-5 py-3 text-sm font-semibold text-white transition hover:bg-violet-400">
                Create your first poll
              </Link>
            </div>
          ) : (
            <div className="divide-y divide-zinc-800/80">
              {polls.map((poll) => {
                const busy = busyId === poll.id
                return (
                  <div key={poll.id} className="flex flex-col gap-4 px-6 py-5 lg:flex-row lg:items-start lg:justify-between">
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className={`inline-flex items-center rounded-full px-2.5 py-1 text-xs font-medium ${poll.isClosed ? 'bg-zinc-800 text-zinc-300' : 'bg-emerald-500/10 text-emerald-300 ring-1 ring-emerald-500/20'}`}>
                          {poll.isClosed ? 'Closed' : 'Live'}
                        </span>
                        {poll.allowMultiple ? (
                          <span className="inline-flex items-center rounded-full bg-zinc-800 px-2.5 py-1 text-xs font-medium text-zinc-300">
                            Multiple choice
                          </span>
                        ) : null}
                        <span className="text-xs text-zinc-500">Created {formatDate(poll.createdAt)}</span>
                      </div>

                      <Link to={`/poll/${poll.id}`} className="mt-3 block text-base font-semibold text-white transition hover:text-violet-300">
                        {poll.question}
                      </Link>

                      <div className="mt-3 flex flex-wrap gap-x-4 gap-y-1 text-sm text-zinc-400">
                        <span>{poll.options?.length || 0} options</span>
                        <span>{poll.totalVotes || 0} {(poll.totalVotes || 0) === 1 ? 'vote' : 'votes'}</span>
                        {poll.expiresAt ? <span>Expires {formatDate(poll.expiresAt)}</span> : null}
                      </div>
                    </div>

                    <div className="flex flex-wrap items-center gap-2 lg:justify-end">
                      <button
                        type="button"
                        onClick={() => copyLink(poll.id)}
                        className="rounded-lg border border-zinc-700 bg-zinc-950 px-3 py-2 text-sm font-medium text-zinc-200 transition hover:bg-zinc-800"
                      >
                        {copiedId === poll.id ? 'Copied!' : 'Copy link'}
                      </button>
                      <Link
                        to={`/poll/${poll.id}`}
                        className="rounded-lg border border-zinc-700 bg-zinc-950 px-3 py-2 text-sm font-medium text-zinc-200 transition hover:bg-zinc-800"
                      >
                        View
                      </Link>
                      {!poll.isClosed ? (
                        <button
                          type="button"
                          onClick={() => closePoll(poll.id)}
                          disabled={busy}
                          className="rounded-lg border border-zinc-700 bg-zinc-950 px-3 py-2 text-sm font-medium text-zinc-200 transition hover:bg-zinc-800 disabled:cursor-not-allowed disabled:opacity-50"
                        >
                          {busy ? 'Working...' : 'Close'}
                        </button>
                      ) : null}
                      <button
                        type="button"
                        onClick={() => deletePoll(poll.id)}
                        disabled={busy}
                        className="rounded-lg border border-red-500/20 bg-red-500/10 px-3 py-2 text-sm font-medium text-red-300 transition hover:bg-red-500/15 disabled:cursor-not-allowed disabled:opacity-50"
                      >
                        {busy ? 'Working...' : 'Delete'}
                      </button>
                    </div>
                  </div>
                )
              })}
            </div>
          )}
        </section>
      </main>
    </div>
  )
}

function StatCard({ label, value, description }) {
  return (
    <div className="rounded-2xl border border-zinc-800/80 bg-zinc-900/50 p-5">
      <p className="text-sm text-zinc-400">{label}</p>
      <p className="mt-3 text-3xl font-semibold tracking-tight text-white">{value}</p>
      <p className="mt-2 text-sm text-zinc-500">{description}</p>
    </div>
  )
}
