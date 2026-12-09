import { Link, Navigate } from 'react-router'
import { homeFor, useMe } from '../auth/useMe'
import { Brand } from '../components/AppShell'
import { useTitle } from '../components/hooks'

// Landing is the public front page. A first-time visitor learns what
// PaySplit does, how, and why the money is safe before being asked to sign
// up. Someone already signed in goes straight to their home page.
export default function Landing() {
  const { data: user, isPending } = useMe()
  useTitle('Your salary, split automatically')
  if (user) return <Navigate to={homeFor(user)} replace />
  if (isPending) return null

  return (
    <div className="min-h-screen bg-page text-ink">
      <a href="#main" className="sr-only focus:not-sr-only focus:fixed focus:left-4 focus:top-4 focus:z-50 focus:rounded-lg focus:bg-white focus:px-4 focus:py-2 focus:text-ink focus:shadow">
        Skip to main content
      </a>
      <div className="bg-[radial-gradient(ellipse_at_bottom_left,#0c3a5e_0%,#0b0f14_55%,#050607_100%)] text-white">
        <header className="mx-auto flex max-w-6xl items-center justify-between gap-4 px-4 py-5 sm:px-8">
          <Brand to="/" light />
          <nav aria-label="Account" className="flex items-center gap-2 text-sm">
            <Link to="/login" className="rounded-xl px-3 py-2 font-medium text-white/90 hover:text-white focus:outline-none focus-visible:ring-2 focus-visible:ring-white">Sign in</Link>
            <Link to="/register" className="rounded-xl bg-white px-4 py-2 font-medium text-ink hover:bg-brand-50 focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-300">Create account</Link>
          </nav>
        </header>
        <main id="main">
          <section aria-labelledby="hero" className="mx-auto grid max-w-6xl items-center gap-10 px-4 pb-16 pt-8 sm:px-8 lg:grid-cols-2 lg:pb-24 lg:pt-16">
            <div>
              <p className="text-sm font-medium text-brand-300">Automatic salary splitting</p>
              <h1 id="hero" className="mt-3 text-4xl font-semibold tracking-tight sm:text-5xl">
                Your salary, split the moment it lands.
              </h1>
              <p className="mt-5 max-w-xl text-lg text-white/75">
                Set the rules once: rent, savings, family. When your salary arrives, PaySplit pays each one in your
                order, and every kobo is accounted for.
              </p>
              <div className="mt-8 flex flex-wrap gap-3">
                <Link to="/register" className="inline-flex h-12 items-center rounded-xl bg-brand-700 px-6 font-medium text-white hover:bg-brand-800 focus:outline-none focus-visible:ring-2 focus-visible:ring-white focus-visible:ring-offset-2 focus-visible:ring-offset-[#0b0f14]">
                  Create your free account
                </Link>
                <Link to="/login" className="inline-flex h-12 items-center rounded-xl border border-white/25 px-6 font-medium text-white hover:bg-white/10 focus:outline-none focus-visible:ring-2 focus-visible:ring-white">
                  Sign in
                </Link>
              </div>
            </div>
            <ExampleSplit />
          </section>
        </main>
      </div>

      <section aria-labelledby="how" className="mx-auto max-w-6xl px-4 py-16 sm:px-8">
        <h2 id="how" className="text-2xl font-semibold tracking-tight">How it works</h2>
        <ol className="mt-8 grid gap-6 md:grid-cols-3">
          {[
            ['Verify once', 'Confirm your email, then your identity with your NIN or BVN and a quick selfie. You get your own salary account number.'],
            ['Set your rules', 'Send a fixed amount or a percentage to wallets (rent, savings, a trip) or to people you pay every month. You choose the order.'],
            ['Get paid, it splits itself', 'When salary reaches your account, the rules run in order. What a rule can’t be paid in full is skipped and stays in your salary.'],
          ].map(([title, body], i) => (
            <li key={title} className="rounded-[20px] border border-line bg-white p-6">
              <span aria-hidden="true" className="grid size-9 place-items-center rounded-full bg-brand-50 font-semibold text-brand-800">{i + 1}</span>
              <h3 className="mt-4 font-semibold">{title}</h3>
              <p className="mt-2 text-sm text-label">{body}</p>
            </li>
          ))}
        </ol>
      </section>

      <section aria-labelledby="safe" className="border-y border-line bg-white">
        <div className="mx-auto max-w-6xl px-4 py-16 sm:px-8">
          <h2 id="safe" className="text-2xl font-semibold tracking-tight">Built to be trusted with money</h2>
          <ul className="mt-8 grid gap-6 sm:grid-cols-2 lg:grid-cols-4">
            {[
              ['Verified people only', 'No money moves until your identity is confirmed.'],
              ['Never paid twice', 'Repeated notices and double clicks can’t move money a second time.'],
              ['Every kobo recorded', 'A double-entry ledger: each movement has two sides that always balance.'],
              ['You see everything', 'Each split, skip and transfer is in your history, with receipts and statements.'],
            ].map(([title, body]) => (
              <li key={title}>
                <h3 className="font-semibold">{title}</h3>
                <p className="mt-2 text-sm text-label">{body}</p>
              </li>
            ))}
          </ul>
        </div>
      </section>

      <footer className="mx-auto max-w-6xl px-4 py-10 text-sm text-label sm:px-8">
        <p>
          PaySplit is a demo built for an assessment. It runs on payment and identity <strong className="font-medium text-ink">sandboxes</strong>:
          no real money moves.
        </p>
        <p className="mt-2"><Link to="/admin/login" className="font-medium text-brand-700 hover:underline">Admin sign in</Link></p>
      </footer>
    </div>
  )
}

// ExampleSplit is the ₦600,000 example from the brief, drawn as the split a
// customer would see. It's a static picture, labelled as an example.
function ExampleSplit() {
  const rows = [
    { name: 'Rent', amount: '₦200,000', share: 'w-[33%]', colour: 'bg-[#33a7f5]' },
    { name: 'Savings (20%)', amount: '₦120,000', share: 'w-[20%]', colour: 'bg-[#33f5f1]' },
    { name: 'Mum', amount: '₦50,000', share: 'w-[8%]', colour: 'bg-white' },
    { name: 'Emergency fund', amount: '₦40,000', share: 'w-[7%]', colour: 'bg-[#0f3795]' },
  ]
  return (
    <figure className="rounded-[28px] border border-white/10 bg-white/5 p-6 backdrop-blur sm:p-8">
      <figcaption className="text-sm text-white/70">Example: a ₦600,000 salary arrives</figcaption>
      <div aria-hidden="true" className="mt-5 flex h-4 overflow-hidden rounded-full bg-white/15">
        {rows.map((r) => <span key={r.name} className={`h-full ${r.share} ${r.colour} border-r-2 border-[#0b0f14] last:border-r-0`} />)}
      </div>
      <ul className="mt-6 space-y-3">
        {rows.map((r) => (
          <li key={r.name} className="flex items-center justify-between gap-4 text-sm">
            <span className="flex items-center gap-3">
              <span aria-hidden="true" className={`size-3 rounded-full ${r.colour}`} />
              {r.name}
            </span>
            <span className="font-medium tabular-nums">{r.amount}</span>
          </li>
        ))}
        <li className="flex items-center justify-between gap-4 border-t border-white/10 pt-3 text-sm">
          <span className="text-white/75">Stays in your salary account</span>
          <span className="font-semibold tabular-nums text-[#7ee2a0]">₦190,000</span>
        </li>
      </ul>
    </figure>
  )
}
