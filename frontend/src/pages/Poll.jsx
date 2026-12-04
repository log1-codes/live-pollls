import { useEffect, useMemo, useRef, useState } from 'react'
import { Link, useLocation, useParams } from 'react-router-dom'
import { QRCodeSVG } from 'qrcode.react'
import api from '../api/client'
import { useAuth } from '../context/useAuth'
import { useLivePoll } from '../hooks/useLivePoll'
import { useToast } from '../hooks/useToast'

const VOTER_ID_KEY = 'live_poll_voter_id'

function getOrCreateVoterId() {
  const existing = localStorage.getItem(VOTER_ID_KEY)
  if (existing) return existing
  const id = crypto.randomUUID?.() || `${Date.now()}-${Math.random().toString(16).slice(2)}`
  localStorage.setItem(VOTER_ID_KEY, id)
  return id
}

function votedStorageKey(pollId) {
  return `live_poll_voted_${pollId}`
}

function getVotedLocally(pollId) {
  return localStorage.getItem(votedStorageKey(pollId)) === '1'
}

function markVotedLocally(pollId) {
  localStorage.setItem(votedStorageKey(pollId), '1')
}

function pollShareUrl(pollId) {
  return `${window.location.origin}/poll/${pollId}`
}

function isExpired(poll) {
  if (!poll?.expiresAt) return false
  const time = new Date(poll.expiresAt).getTime()
  return Number.isFinite(time) && time <= Date.now()
}

function formatExpiry(value) {
  if (!value) return ''
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return ''
  return date.toLocaleString()
}

function StatusBadge({ status }) {
  const styles = {
    live: 'bg-emerald-500/10 text-emerald-300 ring-emerald-500/20',
    connecting: 'bg-amber-500/10 text-amber-300 ring-amber-500/20',
    reconnecting: 'bg-amber-500/10 text-amber-300 ring-amber-500/20',
    closed: 'bg-zinc-800 text-zinc-400 ring-zinc-700/50',
  }
  const labels = {
    live: 'Live',
    connecting: 'Connecting',
    reconnecting: 'Reconnecting',
    closed: 'Offline',
  }
  const dot = {
    live: 'bg-emerald-400',
    connecting: 'bg-amber-400 animate-pulse',
    reconnecting: 'bg-amber-400 animate-pulse',
    closed: 'bg-zinc-500',
  }

  return (
    <span className={`inline-flex items-center gap-2 rounded-full px-3 py-1 text-xs font-medium ring-1 ${styles[status] || styles.closed}`}>
      <span className={`h-1.5 w-1.5 rounded-full ${dot[status] || dot.closed}`} />
      {labels[status] || 'Offline'}
    </span>
  )
}

function PollSkeleton() {
  return (
    <div className="space-y-6 animate-pulse">
      <div>
        <div className="flex gap-2">
          <div className="h-6 w-16 rounded-full bg-zinc-800" />
          <div className="h-6 w-24 rounded-full bg-zinc-800" />
          <div className="h-6 w-24 rounded-full bg-zinc-800" />
        </div>
        <div className="mt-5 h-9 w-3/4 rounded-lg bg-zinc-800" />
        <div className="mt-3 h-4 w-48 rounded bg-zinc-800/80" />
      </div>
      <div className="rounded-2xl border border-zinc-800/80 bg-zinc-900/50 p-6 space-y-4">
        <div className="h-4 w-28 rounded bg-zinc-800" />
        {[1, 2, 3].map((item) => (
          <div key={item} className="rounded-xl border border-zinc-800 bg-zinc-950/40 p-4">
            <div className="mb-3 flex justify-between gap-4">
              <div className="h-4 w-40 rounded bg-zinc-800" />
              <div className="h-4 w-16 rounded bg-zinc-800" />
            </div>
            <div className="h-3 rounded-full bg-zinc-800" />
          </div>
        ))}
      </div>
      <div className="rounded-2xl border border-zinc-800/80 bg-zinc-900/50 p-6">
        <div className="h-4 w-28 rounded bg-zinc-800" />
        <div className="mt-4 flex gap-4">
          <div className="h-28 w-28 rounded-xl bg-zinc-800" />
          <div className="flex-1 space-y-3">
            <div className="h-4 w-full rounded bg-zinc-800" />
            <div className="h-11 w-full rounded-xl bg-zinc-800" />
          </div>
        </div>
      </div>
    </div>
  )
}

export default function Poll() {
  const { id } = useParams()
  const location = useLocation()
  const { isAuthenticated, user } = useAuth()
  const { showToast } = useToast()
  const created = Boolean(location.state?.created)

  const [poll, setPoll] = useState(location.state?.poll || null)
  const [initialCounts, setInitialCounts] = useState({})
  const [initialTotal, setInitialTotal] = useState(0)
  const [loading, setLoading] = useState(true)
  const [loadError, setLoadError] = useState('')
  const [selected, setSelected] = useState([])
  const [hasVoted, setHasVoted] = useState(() => getVotedLocally(id))
  const [submitting, setSubmitting] = useState(false)
  const [voteError, setVoteError] = useState('')
  const [copied, setCopied] = useState(false)
  const [closing, setClosing] = useState(false)
  const createdToastRef = useRef(false)

  useEffect(() => {
    if (created && !createdToastRef.current) {
      createdToastRef.current = true
      showToast('Poll created. Share it with your audience.', 'success')
    }
  }, [created, showToast])

  const { counts: liveCounts, totalVotes: liveTotal, viewers, status: wsStatus } = useLivePoll(poll ? id : null)

  // Prefer live WS data once it arrives (hook initializes empty/0).
  const hasLiveData = wsStatus === 'live' || Object.keys(liveCounts).length > 0 || liveTotal > 0
  const counts = hasLiveData ? liveCounts : initialCounts
  const totalVotes = hasLiveData ? liveTotal : initialTotal

  const shareUrl = useMemo(() => pollShareUrl(id), [id])
  const expired = isExpired(poll)
  const closed = Boolean(poll?.isClosed) || expired
  const showResults = hasVoted || closed
  const isOwner = Boolean(isAuthenticated && user?.id && poll?.creatorId && user.id === poll.creatorId)

  const leadingOptionIds = useMemo(() => {
    if (!poll?.options?.length || totalVotes <= 0) return new Set()
    let max = 0
    for (const option of poll.options) {
      const count = counts[option.id] || 0
      if (count > max) max = count
    }
    if (max <= 0) return new Set()
    return new Set(poll.options.filter((option) => (counts[option.id] || 0) === max).map((option) => option.id))
  }, [poll, counts, totalVotes])

  useEffect(() => {
    // oxlint-disable-next-line react/set-state-in-effect -- reset per-poll local UI state
    setHasVoted(getVotedLocally(id))
    setSelected([])
    setVoteError('')
  }, [id])

  useEffect(() => {
    let cancelled = false
    // oxlint-disable-next-line react/set-state-in-effect -- reset state when poll id changes
    setLoading(true)
    setLoadError('')

    api
      .get(`/api/polls/${id}`)
      .then((response) => {
        if (cancelled) return
        setPoll(response.data.poll)
        setInitialCounts(response.data.counts || {})
        setInitialTotal(response.data.totalVotes || 0)
      })
      .catch((err) => {
        if (cancelled) return
        setLoadError(err.message || 'Unable to load this poll.')
      })
      .finally(() => {
        if (!cancelled) setLoading(false)
      })

    return () => {
      cancelled = true
    }
  }, [id])

  function toggleOption(optionId) {
    if (showResults || submitting) return
    setVoteError('')

    if (poll?.allowMultiple) {
      setSelected((current) =>
        current.includes(optionId) ? current.filter((value) => value !== optionId) : [...current, optionId],
      )
    } else {
      setSelected([optionId])
    }
  }

  async function submitVote() {
    if (!poll || showResults) return
    if (selected.length === 0) {
      setVoteError('Select an option before voting.')
      return
    }

    setSubmitting(true)
    setVoteError('')
    try {
      const response = await api.post(
        `/api/polls/${id}/vote`,
        { optionIds: selected },
        { headers: { 'X-Voter-ID': getOrCreateVoterId() } },
      )
      markVotedLocally(id)
      setHasVoted(true)
      if (response.data?.counts) setInitialCounts(response.data.counts)
      if (typeof response.data?.totalVotes === 'number') setInitialTotal(response.data.totalVotes)
      showToast('Vote counted.', 'success')
    } catch (err) {
      if (err.code === 'already_voted') {
        markVotedLocally(id)
        setHasVoted(true)
        setVoteError('')
        showToast('You have already voted on this poll.', 'info')
        return
      }
      if (err.code === 'poll_closed' || err.code === 'poll_expired') {
        // Refresh poll state so the UI shows closed/expired.
        try {
          const refreshed = await api.get(`/api/polls/${id}`)
          setPoll(refreshed.data.poll)
          setInitialCounts(refreshed.data.counts || {})
          setInitialTotal(refreshed.data.totalVotes || 0)
        } catch {
          // ignore refresh failure; show the original error
        }
      }
      const message = err.message || 'Unable to submit your vote.'
      setVoteError(message)
      showToast(message, 'error')
    } finally {
      setSubmitting(false)
    }
  }

  async function copyLink() {
    try {
      await navigator.clipboard.writeText(shareUrl)
      setCopied(true)
      showToast('Poll link copied.', 'success')
      setTimeout(() => setCopied(false), 2000)
    } catch {
      const input = document.createElement('input')
      input.value = shareUrl
      document.body.appendChild(input)
      input.select()
      document.execCommand('copy')
      document.body.removeChild(input)
      setCopied(true)
      showToast('Poll link copied.', 'success')
      setTimeout(() => setCopied(false), 2000)
    }
  }

  async function closePoll() {
    if (!poll || poll.isClosed) return
    setClosing(true)
    try {
      const response = await api.patch(`/api/polls/${poll.id}/close`)
      const updated = response.data?.poll || {}
      setPoll((current) => ({ ...current, ...updated, isClosed: true }))
      showToast('Poll closed.', 'success')
    } catch (err) {
      showToast(err.message || 'Unable to close poll.', 'error')
    } finally {
      setClosing(false)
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
              <p className="text-xs text-zinc-500">Public poll</p>
            </div>
          </Link>
          <div className="flex items-center gap-3">
            <StatusBadge status={wsStatus} />
            {isAuthenticated ? (
              <Link to="/dashboard" className="rounded-xl border border-zinc-700 bg-zinc-900 px-4 py-2 text-sm font-medium text-zinc-200 transition hover:bg-zinc-800">
                Dashboard
              </Link>
            ) : null}
          </div>
        </div>
      </header>

      <main className="mx-auto max-w-3xl px-4 py-8 sm:px-6 sm:py-10">
        {created ? (
          <div className="mb-6 rounded-xl border border-emerald-500/20 bg-emerald-500/10 px-4 py-3 text-sm text-emerald-300">
            Poll created. Share the link below to start collecting votes.
          </div>
        ) : null}

        {loading ? (
          <PollSkeleton />
        ) : loadError ? (
          <div className="rounded-2xl border border-red-500/20 bg-red-500/10 p-6">
            <h1 className="text-lg font-semibold text-white">Could not load poll</h1>
            <p className="mt-2 text-sm text-red-300">{loadError}</p>
            <Link to="/" className="mt-4 inline-block text-sm font-medium text-violet-400 hover:text-violet-300">
              Go home
            </Link>
          </div>
        ) : poll ? (
          <div className="space-y-6">
            <div className="flex flex-col gap-4 sm:flex-row sm:items-start sm:justify-between">
              <div>
                <div className="flex flex-wrap items-center gap-2">
                  <span className={`inline-flex items-center rounded-full px-2.5 py-1 text-xs font-medium ring-1 ${closed ? 'bg-zinc-800 text-zinc-300 ring-zinc-700/50' : 'bg-emerald-500/10 text-emerald-300 ring-emerald-500/20'}`}>
                    {poll.isClosed ? 'Closed' : expired ? 'Expired' : 'Open'}
                  </span>
                  <span className="inline-flex items-center rounded-full bg-zinc-800 px-2.5 py-1 text-xs font-medium text-zinc-300">
                    {poll.allowMultiple ? 'Multiple choice' : 'Single choice'}
                  </span>
                  <span className="inline-flex items-center rounded-full bg-zinc-800 px-2.5 py-1 text-xs font-medium text-zinc-300">
                    {viewers} watching
                  </span>
                </div>

                <h1 className="mt-4 text-3xl font-semibold tracking-tight text-white">{poll.question}</h1>
                <p className="mt-2 text-sm text-zinc-400">
                  {totalVotes} {totalVotes === 1 ? 'vote' : 'votes'}
                  {poll.expiresAt ? <span> · {expired ? 'Expired' : 'Expires'} {formatExpiry(poll.expiresAt)}</span> : null}
                </p>
              </div>

              {isOwner && !poll.isClosed ? (
                <button
                  type="button"
                  onClick={closePoll}
                  disabled={closing}
                  className="inline-flex items-center justify-center self-start rounded-xl border border-amber-500/30 bg-amber-500/10 px-4 py-2.5 text-sm font-medium text-amber-200 transition hover:bg-amber-500/15 disabled:cursor-not-allowed disabled:opacity-60"
                >
                  {closing ? 'Closing...' : 'Close poll'}
                </button>
              ) : null}
            </div>

            {closed && !hasVoted ? (
              <div className="rounded-xl border border-amber-500/20 bg-amber-500/10 px-4 py-3 text-sm text-amber-200">
                {poll.isClosed ? 'This poll is closed. Results are shown below.' : 'This poll has expired. Results are shown below.'}
              </div>
            ) : null}

            {hasVoted && !closed ? (
              <div className="rounded-xl border border-emerald-500/20 bg-emerald-500/10 px-4 py-3 text-sm text-emerald-300">
                Your vote has been counted. Results are updating live.
              </div>
            ) : null}

            <section className="rounded-2xl border border-zinc-800/80 bg-zinc-900/50 p-6">
              <div className="flex items-center justify-between gap-4">
                <h2 className="text-sm font-medium text-zinc-200">
                  {showResults ? 'Results' : 'Cast your vote'}
                </h2>
                <span className="text-xs text-zinc-500">
                  {showResults ? 'Live updates' : poll.allowMultiple ? 'Select one or more' : 'Select one option'}
                </span>
              </div>

              <div className="mt-5 space-y-3">
                {(poll.options || []).map((option) => {
                  const count = counts[option.id] || 0
                  const percent = totalVotes > 0 ? Math.round((count / totalVotes) * 100) : 0
                  const selectedOption = selected.includes(option.id)

                  if (showResults) {
                    const isLeader = leadingOptionIds.has(option.id)
                    return (
                      <div
                        key={option.id}
                        className={`rounded-xl border p-4 transition ${
                          isLeader
                            ? 'border-violet-500/40 bg-violet-500/10'
                            : 'border-zinc-800 bg-zinc-950/40'
                        }`}
                      >
                        <div className="mb-2 flex items-center justify-between gap-4 text-sm">
                          <div className="flex min-w-0 items-center gap-2">
                            <span className={`truncate font-medium ${isLeader ? 'text-white' : 'text-zinc-200'}`}>
                              {option.text}
                            </span>
                            {isLeader ? (
                              <span className="inline-flex shrink-0 items-center rounded-full bg-violet-500/20 px-2 py-0.5 text-[11px] font-medium text-violet-300">
                                Leading
                              </span>
                            ) : null}
                          </div>
                          <span className="shrink-0 tabular-nums text-zinc-400">
                            {percent}% <span className="text-zinc-500">({count})</span>
                          </span>
                        </div>
                        <div className="h-3 overflow-hidden rounded-full bg-zinc-800" aria-hidden="true">
                          <div
                            className={`h-full rounded-full transition-[width] duration-700 ease-out ${
                              isLeader ? 'bg-violet-400' : 'bg-violet-500/70'
                            }`}
                            style={{ width: `${percent}%` }}
                          />
                        </div>
                      </div>
                    )
                  }

                  return (
                    <label
                      key={option.id}
                      className={`flex cursor-pointer items-center gap-4 rounded-xl border px-4 py-4 transition ${
                        selectedOption
                          ? 'border-violet-500/50 bg-violet-500/10'
                          : 'border-zinc-800 bg-zinc-950/40 hover:border-zinc-700 hover:bg-zinc-900'
                      }`}
                    >
                      <input
                        type={poll.allowMultiple ? 'checkbox' : 'radio'}
                        name="poll-option"
                        checked={selectedOption}
                        onChange={() => toggleOption(option.id)}
                        disabled={submitting}
                        className="h-4 w-4 accent-violet-500"
                      />
                      <span className="text-sm text-zinc-200">{option.text}</span>
                    </label>
                  )
                })}
              </div>

              {!showResults ? (
                <div className="mt-6">
                  {voteError ? (
                    <div className="mb-4 rounded-xl border border-red-500/20 bg-red-500/10 px-4 py-3 text-sm text-red-300" role="alert">
                      {voteError}
                    </div>
                  ) : null}
                  <button
                    type="button"
                    onClick={submitVote}
                    disabled={submitting || selected.length === 0}
                    className="inline-flex w-full items-center justify-center rounded-xl bg-violet-500 px-5 py-3 text-sm font-semibold text-white transition hover:bg-violet-400 disabled:cursor-not-allowed disabled:opacity-60 sm:w-auto"
                  >
                    {submitting ? (
                      <>
                        <span className="mr-2 h-4 w-4 animate-spin rounded-full border-2 border-white/30 border-t-white" />
                        Submitting vote...
                      </>
                    ) : (
                      'Submit vote'
                    )}
                  </button>
                </div>
              ) : null}
            </section>

            <section className="rounded-2xl border border-zinc-800/80 bg-zinc-900/50 p-6">
              <div className="flex flex-col gap-5 sm:flex-row sm:items-start">
                <div className="shrink-0 self-start rounded-xl border border-zinc-800 bg-white p-3">
                  <QRCodeSVG value={shareUrl} size={112} bgColor="#ffffff" fgColor="#09090b" level="M" />
                </div>
                <div className="min-w-0 flex-1">
                  <h2 className="text-sm font-medium text-zinc-200">Share this poll</h2>
                  <p className="mt-1 text-xs text-zinc-500">Scan the QR code or copy the link to invite voters.</p>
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
                      className="inline-flex items-center justify-center rounded-xl border border-zinc-700 bg-zinc-950 px-4 py-3 text-sm font-semibold text-zinc-100 transition hover:bg-zinc-800 sm:shrink-0"
                    >
                      {copied ? 'Copied!' : 'Copy link'}
                    </button>
                  </div>
                </div>
              </div>
            </section>
          </div>
        ) : null}
      </main>
    </div>
  )
}
