import { useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import api from '../api/client'
import { useAuth } from '../context/useAuth'

const MIN_OPTIONS = 2
const MAX_OPTIONS = 10
const MAX_QUESTION = 200
const MAX_OPTION = 100

function emptyOption() {
  return { id: crypto.randomUUID?.() || String(Math.random()), value: '' }
}

function validate(values) {
  const errors = {}
  const question = values.question.trim()

  if (!question) errors.question = 'Question is required.'
  else if (question.length < 3) errors.question = 'Question must be at least 3 characters.'
  else if (question.length > MAX_QUESTION) errors.question = `Question must be ${MAX_QUESTION} characters or less.`

  const normalized = values.options.map((option) => option.value.trim())
  const nonEmpty = normalized.filter(Boolean)
  if (values.options.length < MIN_OPTIONS || values.options.length > MAX_OPTIONS) {
    errors.options = `Provide between ${MIN_OPTIONS} and ${MAX_OPTIONS} options.`
  } else if (nonEmpty.length < MIN_OPTIONS) {
    errors.options = 'Please fill in at least 2 options.'
  } else {
    const seen = new Set()
    for (let index = 0; index < normalized.length; index += 1) {
      const value = normalized[index]
      if (!value) {
        errors[`options.${index}`] = 'Option cannot be empty.'
      } else if (value.length > MAX_OPTION) {
        errors[`options.${index}`] = `Option must be ${MAX_OPTION} characters or less.`
      } else if (seen.has(value)) {
        errors[`options.${index}`] = 'Options must be unique.'
      }
      seen.add(value)
    }
  }

  if (values.hasExpiry) {
    if (!values.expiresAt) {
      errors.expiresAt = 'Choose an expiry date and time.'
    } else {
      const expiry = new Date(values.expiresAt)
      if (Number.isNaN(expiry.getTime())) {
        errors.expiresAt = 'Enter a valid expiry date and time.'
      } else if (expiry <= new Date()) {
        errors.expiresAt = 'Expiry must be in the future.'
      }
    }
  }

  return errors
}

export default function CreatePoll() {
  const { user, logout } = useAuth()
  const navigate = useNavigate()

  const [question, setQuestion] = useState('')
  const [options, setOptions] = useState([emptyOption(), emptyOption()])
  const [allowMultiple, setAllowMultiple] = useState(false)
  const [hasExpiry, setHasExpiry] = useState(false)
  const [expiresAt, setExpiresAt] = useState('')
  const [fieldErrors, setFieldErrors] = useState({})
  const [formError, setFormError] = useState('')
  const [submitting, setSubmitting] = useState(false)

  function updateOption(id, value) {
    setOptions((current) =>
      current.map((option) => (option.id === id ? { ...option, value } : option)),
    )
    setFieldErrors((current) => {
      const next = { ...current }
      for (const key of Object.keys(next)) {
        if (key.startsWith('options')) delete next[key]
      }
      return next
    })
    setFormError('')
  }

  function addOption() {
    setOptions((current) => (current.length >= MAX_OPTIONS ? current : [...current, emptyOption()]))
  }

  function removeOption(id) {
    setOptions((current) => (current.length <= MIN_OPTIONS ? current : current.filter((option) => option.id !== id)))
  }

  async function handleSubmit(event) {
    event.preventDefault()
    setFormError('')

    const values = { question, options, allowMultiple, hasExpiry, expiresAt }
    const nextErrors = validate(values)
    if (Object.keys(nextErrors).length > 0) {
      setFieldErrors(nextErrors)
      return
    }

    setSubmitting(true)
    try {
      const payload = {
        question: question.trim(),
        options: options.map((option) => option.value.trim()),
        allowMultiple,
      }
      if (hasExpiry && expiresAt) {
        payload.expiresAt = new Date(expiresAt).toISOString()
      }

      const response = await api.post('/api/polls', payload)
      const poll = response.data.poll
      navigate(`/polls/${poll.id}`, { replace: true, state: { created: true, poll } })
    } catch (error) {
      const fields = error.fields || {}
      setFieldErrors(fields)
      setFormError(error.message || 'Unable to create poll.')
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <div className="min-h-svh bg-zinc-950 text-zinc-100">
      <header className="border-b border-zinc-800/80 bg-zinc-950/80 backdrop-blur">
        <div className="mx-auto flex max-w-6xl items-center justify-between gap-4 px-4 py-4 sm:px-6">
          <Link to="/dashboard" className="flex items-center gap-3">
            <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-violet-500/15 text-violet-400 ring-1 ring-violet-500/20">
              <svg aria-hidden="true" viewBox="0 0 24 24" className="h-5 w-5" fill="none" stroke="currentColor" strokeWidth="1.8">
                <path d="M4 7h16M4 12h16M4 17h10" strokeLinecap="round" />
              </svg>
            </div>
            <div>
              <p className="text-sm font-semibold text-white">Live Poll</p>
              <p className="text-xs text-zinc-500">Create poll</p>
            </div>
          </Link>
          <div className="flex items-center gap-3">
            <span className="hidden text-sm text-zinc-400 sm:block">{user?.email}</span>
            <button type="button" onClick={logout} className="rounded-xl border border-zinc-700 bg-zinc-900 px-4 py-2 text-sm font-medium text-zinc-200 transition hover:border-zinc-600 hover:bg-zinc-800">
              Log out
            </button>
          </div>
        </div>
      </header>

      <main className="mx-auto max-w-3xl px-4 py-8 sm:px-6 sm:py-10">
        <div className="mb-8">
          <Link to="/dashboard" className="text-sm text-zinc-400 transition hover:text-zinc-200">
            ← Back to dashboard
          </Link>
          <h1 className="mt-4 text-3xl font-semibold tracking-tight text-white">Create a poll</h1>
          <p className="mt-2 text-sm text-zinc-400">
            Ask a question, add options, and share a live link with your audience.
          </p>
        </div>

        <form onSubmit={handleSubmit} noValidate className="space-y-6">
          {formError ? (
            <div className="rounded-xl border border-red-500/20 bg-red-500/10 px-4 py-3 text-sm text-red-300" role="alert">
              {formError}
            </div>
          ) : null}

          <section className="rounded-2xl border border-zinc-800/80 bg-zinc-900/50 p-6">
            <label htmlFor="question" className="mb-2 block text-sm font-medium text-zinc-200">
              Question
            </label>
            <textarea
              id="question"
              name="question"
              rows={3}
              value={question}
              onChange={(event) => {
                setQuestion(event.target.value)
                setFieldErrors((current) => ({ ...current, question: '' }))
                setFormError('')
              }}
              placeholder="What do you want to ask?"
              maxLength={MAX_QUESTION}
              className="w-full rounded-xl border border-zinc-700 bg-zinc-950/60 px-4 py-3 text-sm text-white outline-none transition placeholder:text-zinc-500 focus:border-violet-500 focus:ring-2 focus:ring-violet-500/20"
              aria-invalid={Boolean(fieldErrors.question)}
              aria-describedby={fieldErrors.question ? 'question-error' : undefined}
            />
            <div className="mt-2 flex items-start justify-between gap-4">
              {fieldErrors.question ? (
                <p id="question-error" className="text-sm text-red-400">{fieldErrors.question}</p>
              ) : (
                <p className="text-xs text-zinc-500">3–200 characters.</p>
              )}
              <p className="text-xs text-zinc-500">{question.trim().length}/{MAX_QUESTION}</p>
            </div>
          </section>

          <section className="rounded-2xl border border-zinc-800/80 bg-zinc-900/50 p-6">
            <div className="flex items-start justify-between gap-4">
              <div>
                <h2 className="text-sm font-medium text-zinc-200">Options</h2>
                <p className="mt-1 text-xs text-zinc-500">Add 2–10 options. Each must be unique.</p>
              </div>
              <button
                type="button"
                onClick={addOption}
                disabled={options.length >= MAX_OPTIONS}
                className="rounded-lg border border-zinc-700 bg-zinc-950 px-3 py-2 text-sm text-zinc-200 transition hover:border-zinc-600 hover:bg-zinc-800 disabled:cursor-not-allowed disabled:opacity-50"
              >
                Add option
              </button>
            </div>

            {fieldErrors.options ? (
              <p className="mt-4 text-sm text-red-400">{fieldErrors.options}</p>
            ) : null}

            <div className="mt-4 space-y-3">
              {options.map((option, index) => {
                const error = fieldErrors[`options.${index}`]
                return (
                  <div key={option.id}>
                    <div className="flex items-center gap-3">
                      <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-zinc-800 text-xs font-medium text-zinc-400">
                        {index + 1}
                      </span>
                      <input
                        type="text"
                        value={option.value}
                        onChange={(event) => updateOption(option.id, event.target.value)}
                        placeholder={`Option ${index + 1}`}
                        maxLength={MAX_OPTION}
                        className="w-full rounded-xl border border-zinc-700 bg-zinc-950/60 px-4 py-3 text-sm text-white outline-none transition placeholder:text-zinc-500 focus:border-violet-500 focus:ring-2 focus:ring-violet-500/20"
                        aria-label={`Option ${index + 1}`}
                        aria-invalid={Boolean(error)}
                      />
                      <button
                        type="button"
                        onClick={() => removeOption(option.id)}
                        disabled={options.length <= MIN_OPTIONS}
                        className="rounded-lg border border-zinc-800 px-3 py-3 text-sm text-zinc-400 transition hover:border-red-500/30 hover:bg-red-500/10 hover:text-red-300 disabled:cursor-not-allowed disabled:opacity-40"
                        aria-label={`Remove option ${index + 1}`}
                      >
                        Remove
                      </button>
                    </div>
                    {error ? <p className="mt-2 pl-12 text-sm text-red-400">{error}</p> : null}
                  </div>
                )
              })}
            </div>
          </section>

          <section className="rounded-2xl border border-zinc-800/80 bg-zinc-900/50 p-6 space-y-5">
            <div className="flex items-start justify-between gap-4">
              <div>
                <label htmlFor="allowMultiple" className="text-sm font-medium text-zinc-200">
                  Allow multiple choices
                </label>
                <p className="mt-1 text-xs text-zinc-500">Let voters select more than one option.</p>
              </div>
              <button
                id="allowMultiple"
                type="button"
                role="switch"
                aria-checked={allowMultiple}
                onClick={() => setAllowMultiple((value) => !value)}
                className={`relative inline-flex h-7 w-12 shrink-0 items-center rounded-full transition ${allowMultiple ? 'bg-violet-500' : 'bg-zinc-700'}`}
              >
                <span className={`inline-block h-5 w-5 transform rounded-full bg-white transition ${allowMultiple ? 'translate-x-6' : 'translate-x-1'}`} />
              </button>
            </div>

            <div className="border-t border-zinc-800 pt-5">
              <div className="flex items-start justify-between gap-4">
                <div>
                  <label htmlFor="hasExpiry" className="text-sm font-medium text-zinc-200">
                    Set expiry time
                  </label>
                  <p className="mt-1 text-xs text-zinc-500">Optionally close voting automatically at a specific time.</p>
                </div>
                <button
                  id="hasExpiry"
                  type="button"
                  role="switch"
                  aria-checked={hasExpiry}
                  onClick={() => {
                    setHasExpiry((value) => !value)
                    setFieldErrors((current) => ({ ...current, expiresAt: '' }))
                  }}
                  className={`relative inline-flex h-7 w-12 shrink-0 items-center rounded-full transition ${hasExpiry ? 'bg-violet-500' : 'bg-zinc-700'}`}
                >
                  <span className={`inline-block h-5 w-5 transform rounded-full bg-white transition ${hasExpiry ? 'translate-x-6' : 'translate-x-1'}`} />
                </button>
              </div>

              {hasExpiry ? (
                <div className="mt-4">
                  <label htmlFor="expiresAt" className="mb-2 block text-sm text-zinc-300">
                    Expiry date & time
                  </label>
                  <input
                    id="expiresAt"
                    type="datetime-local"
                    value={expiresAt}
                    onChange={(event) => {
                      setExpiresAt(event.target.value)
                      setFieldErrors((current) => ({ ...current, expiresAt: '' }))
                    }}
                    className="w-full rounded-xl border border-zinc-700 bg-zinc-950/60 px-4 py-3 text-sm text-white outline-none transition focus:border-violet-500 focus:ring-2 focus:ring-violet-500/20 sm:max-w-xs"
                    aria-invalid={Boolean(fieldErrors.expiresAt)}
                  />
                  {fieldErrors.expiresAt ? (
                    <p className="mt-2 text-sm text-red-400">{fieldErrors.expiresAt}</p>
                  ) : null}
                </div>
              ) : null}
            </div>
          </section>

          <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
            <Link
              to="/dashboard"
              className="inline-flex items-center justify-center rounded-xl border border-zinc-700 bg-zinc-900 px-5 py-3 text-sm font-medium text-zinc-200 transition hover:bg-zinc-800"
            >
              Cancel
            </Link>
            <button
              type="submit"
              disabled={submitting}
              className="inline-flex items-center justify-center rounded-xl bg-violet-500 px-5 py-3 text-sm font-semibold text-white transition hover:bg-violet-400 focus:outline-none focus:ring-2 focus:ring-violet-500/40 disabled:cursor-not-allowed disabled:opacity-60"
            >
              {submitting ? (
                <>
                  <span className="mr-2 h-4 w-4 animate-spin rounded-full border-2 border-white/30 border-t-white" />
                  Creating poll...
                </>
              ) : (
                'Create poll'
              )}
            </button>
          </div>
        </form>
      </main>
    </div>
  )
}
