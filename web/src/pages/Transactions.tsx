import { useState, type FormEvent } from 'react'
import { useLocation, useSearchParams } from 'react-router'
import { displayName, useBeneficiaries } from '../api/beneficiaries'
import {
  lagosDate, statementUrl, txStatusLabel, txTypeLabel, type TxFilters, type TxStatus, type TxType,
} from '../api/transactions'
import { useWallets } from '../api/wallets'
import { AppShell, card, PageHeader, primaryButton, quietButton } from '../components/AppShell'
import { ActivityTable } from '../components/ActivityTable'
import { Field, SelectField } from '../components/ui'

// Transactions (FR-22, FR-23): every movement of the customer's money,
// with filters, search, paging and statement downloads.
// A wallet or beneficiary page's "See all" opens this page with ?walletId=
// or ?beneficiaryId=, and the list starts filtered to it.
export default function Transactions() {
  const [params] = useSearchParams()
  const { hash } = useLocation()
  const [initial] = useState<TxFilters>(() => ({ walletId: params.get('walletId') ?? '', beneficiaryId: params.get('beneficiaryId') ?? '' }))
  const [filters, setFilters] = useState<TxFilters>(initial)
  const [showFilters, setShowFilters] = useState(() => !!(initial.walletId || initial.beneficiaryId))
  // The dashboard's Export button links to #statement, which opens it.
  const [statement, setStatement] = useState(() => hash === '#statement')
  return (
    <AppShell>
      <PageHeader title="Transactions" crumbs={[{ to: '/dashboard', label: 'Dashboard' }, { label: 'Transactions' }]}
        actions={
          <button type="button" aria-expanded={statement} aria-controls="statement-panel" onClick={() => setStatement(!statement)}
            className="inline-flex h-[60px] items-center gap-2 rounded-xl bg-cta px-4 text-base text-white hover:bg-cta-hover focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500 focus-visible:ring-offset-2">
            <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5" fill="none" stroke="currentColor" strokeWidth="1.8"><path d="M12 15V3M8 7l4-4 4 4M5 13v6a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2v-6" strokeLinecap="round" strokeLinejoin="round" /></svg>
            Export Statement CSV
          </button>
        } />
      {statement && <Statement />}
      <div className="rounded-[30px] border border-line bg-white p-3 sm:p-4">
        <ActivityTable id="tx-history" title="Transaction & Splits History" limit={10} reference paged filters={filters}
          kinds={[{ label: 'All', type: '' }, { label: 'Wallet', type: 'wallet_allocation' }, { label: 'Beneficiary', type: 'transfer' }]}
          tools={
            <button type="button" aria-expanded={showFilters} aria-controls="tx-filters" onClick={() => setShowFilters(!showFilters)}
              className={`h-10 rounded-xl border border-line px-3 text-sm focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500 ${dirty(filters) ? 'bg-brand-50 text-brand-800' : 'bg-white text-ink hover:bg-white/70'}`}>
              Filters{dirty(filters) && <span className="sr-only"> (some applied)</span>}
            </button>
          }
          panel={showFilters && <Filters initial={initial} onApply={setFilters} />} />
      </div>
    </AppShell>
  )
}

const dirty = (f: TxFilters) => Object.values(f).some(Boolean)

// Filters are applied on submit, not on every key, so typing in the search
// box doesn't send a request per letter.
function Filters({ initial, onApply }: { initial: TxFilters; onApply: (f: TxFilters) => void }) {
  const { data: wallets } = useWallets()
  const { data: beneficiaries } = useBeneficiaries()
  const [type, setType] = useState('')
  const [status, setStatus] = useState('')
  const [destination, setDestination] = useState(
    initial.walletId ? `wallet:${initial.walletId}` : initial.beneficiaryId ? `beneficiary:${initial.beneficiaryId}` : '')
  const [from, setFrom] = useState('')
  const [to, setTo] = useState('')

  const apply = (e: FormEvent) => {
    e.preventDefault()
    const [kind, id] = destination.split(':')
    onApply({
      type, status, from, to,
      walletId: kind === 'wallet' ? id : '',
      beneficiaryId: kind === 'beneficiary' ? id : '',
    })
  }

  const clear = () => {
    setType('')
    setStatus('')
    setDestination('')
    setFrom('')
    setTo('')
    onApply({})
  }

  return (
    <div id="tx-filters" className="px-3 pt-2 sm:px-4">
      <form noValidate onSubmit={apply} role="search" aria-label="Filter transactions">
        <div className="grid gap-x-4 sm:grid-cols-2 lg:grid-cols-3">
          <SelectField label="Type" name="txType" value={type} onChange={(e) => setType(e.target.value)}>
            <option value="">All types</option>
            {(Object.keys(txTypeLabel) as TxType[]).map((t) => <option key={t} value={t}>{txTypeLabel[t]}</option>)}
          </SelectField>
          <SelectField label="Status" name="txStatus" value={status} onChange={(e) => setStatus(e.target.value)}>
            <option value="">All statuses</option>
            {(Object.keys(txStatusLabel) as TxStatus[]).map((s) => <option key={s} value={s}>{txStatusLabel[s]}</option>)}
          </SelectField>
          <SelectField label="Wallet or beneficiary" name="txDestination" value={destination} onChange={(e) => setDestination(e.target.value)}>
            <option value="">All</option>
            {wallets?.map((w) => <option key={w.id} value={`wallet:${w.id}`}>Wallet: {w.name}</option>)}
            {beneficiaries?.map((b) => <option key={b.id} value={`beneficiary:${b.id}`}>Beneficiary: {displayName(b)}</option>)}
          </SelectField>
          <Field label="From date" name="txFrom" type="date" value={from} onChange={(e) => setFrom(e.target.value)} />
          <Field label="To date" name="txTo" type="date" value={to} onChange={(e) => setTo(e.target.value)} />
        </div>
        <div className="mb-3 flex flex-wrap gap-2">
          <button type="submit" className={primaryButton}>Apply filters</button>
          <button type="button" className={quietButton} onClick={clear}>Clear</button>
        </div>
      </form>
    </div>
  )
}

// Statement downloads are links: the browser fetches them with the session
// cookie and saves the file.
function Statement() {
  // Defaults to this month so far. The initialisers run once, not per render.
  const [from, setFrom] = useState(() => `${lagosDate(new Date()).slice(0, 8)}01`)
  const [to, setTo] = useState(() => lagosDate(new Date()))
  const ready = /^\d{4}-\d{2}-\d{2}$/.test(from) && /^\d{4}-\d{2}-\d{2}$/.test(to)
  return (
    <section id="statement-panel" aria-labelledby="statement" className={card}>
      <h2 id="statement" className="text-lg font-semibold text-ink">Download statement</h2>
      <p className="mt-1 mb-3 text-sm text-label">Every movement in your salary account and wallets, with opening and closing balances.</p>
      <div className="grid gap-x-4 sm:grid-cols-2 lg:max-w-2xl">
        <Field label="From" name="stFrom" type="date" value={from} onChange={(e) => setFrom(e.target.value)} />
        <Field label="To" name="stTo" type="date" value={to} onChange={(e) => setTo(e.target.value)} />
      </div>
      {ready ? (
        <div className="flex flex-wrap gap-2">
          <a href={statementUrl(from, to, 'csv')} download className={primaryButton}>Download CSV</a>
          <a href={statementUrl(from, to, 'pdf')} download className={quietButton}>Download PDF</a>
        </div>
      ) : (
        <p className="text-sm text-label">Choose both dates to download.</p>
      )}
    </section>
  )
}
