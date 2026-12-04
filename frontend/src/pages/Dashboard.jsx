import { useAuth } from '../context/useAuth'

export default function Dashboard() {
  const { user, logout } = useAuth()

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
        <div className="mb-8">
          <p className="text-sm font-medium text-violet-400">Welcome back</p>
          <h1 className="mt-2 text-3xl font-semibold tracking-tight text-white">
            {user?.name ? `Hi, ${user.name.split(' ')[0]}` : 'Your dashboard'}
          </h1>
          <p className="mt-2 max-w-2xl text-sm text-zinc-400">
            Your polls and live results will show up here. This is a placeholder dashboard while poll
            management features are being built.
          </p>
        </div>

        <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
          <StatCard label="Your polls" value="—" description="Create a poll to get started." />
          <StatCard label="Total votes" value="—" description="Votes will appear here in real time." />
          <StatCard label="Active polls" value="—" description="Open polls accepting responses." />
        </div>

        <section className="mt-8 rounded-2xl border border-zinc-800/80 bg-zinc-900/50 p-6 sm:p-8">
          <div className="flex flex-col gap-4 sm:flex-row sm:items-start sm:justify-between">
            <div>
              <h2 className="text-lg font-semibold text-white">No polls yet</h2>
              <p className="mt-2 max-w-xl text-sm text-zinc-400">
                Poll creation and live audience views will be added next. Once available, you&apos;ll be
                able to create a question, share a link, and watch votes update instantly.
              </p>
            </div>
            <button
              type="button"
              disabled
              className="inline-flex items-center justify-center rounded-xl bg-violet-500/50 px-4 py-2.5 text-sm font-semibold text-white/80 cursor-not-allowed"
              title="Poll creation is coming soon"
            >
              Create poll
            </button>
          </div>

          <div className="mt-6 grid gap-3 sm:grid-cols-3">
            <Hint number="1" text="Create a poll with multiple options." />
            <Hint number="2" text="Share the poll link with your audience." />
            <Hint number="3" text="Watch results update live." />
          </div>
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

function Hint({ number, text }) {
  return (
    <div className="flex items-start gap-3 rounded-xl border border-zinc-800 bg-zinc-950/40 p-4">
      <span className="flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-violet-500/15 text-xs font-semibold text-violet-400">
        {number}
      </span>
      <p className="text-sm text-zinc-400">{text}</p>
    </div>
  )
}
