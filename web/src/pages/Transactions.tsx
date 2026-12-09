import { useState, type FormEvent } from 'react'
import { useSearchParams } from 'react-router'
import { displayName, useBeneficiaries } from '../api/beneficiaries'
import {
  lagosDate, statementUrl, txStatusLabel, txTypeLabel, useTransactions, type TxFilters, type TxStatus, type TxType,
} from '../api/transactions'
import { useWallets } from '../api/wallets'
import { useJumpToHash } from '../components/hooks'
import { AppShell, JumpButton, card, PageHeader, primaryButton, quietButton, tray } from '../components/AppShell'
import { TxRow } from '../components/TxRow'
import { Field, SelectField } from '../components/ui'

// Transactions (FR-22, FR-23): every movement of the customer's money,
// with filters, search, paging and statement downloads.
// A wallet or beneficiary page's "See all" opens this page with ?walletId=
// or ?beneficiaryId=, and the list starts filtered to it.
export default function Transactions() {
  useJumpToHash()
  const [params] = useSearchParams()
  const [initial] = useState<TxFilters>(() => ({ walletId: params.get('walletId') ?? '', beneficiaryId: params.get('beneficiaryId') ?? '' }))
  const [filters, setFilters] = useState<TxFilters>(initial)
  return (
    <AppShell>
      <div className="space-y-6">
        <PageHeader title="Transactions" crumbs={[{ to: '/dashboard', label: 'Dashboard' }, { label: 'Transactions' }]}
          actions={<JumpButton to="statement-panel">Export statement</JumpButton>} />
        <section aria-labelledby="tx-list" className={tray}>
          <h2 id="tx-list" className="px-3 pb-1 pt-2 text-lg font-semibold text-ink">History</h2>
          <Filters initial={initial} onApply={setFilters} />
          <TxList filters={filters} />
        </section>
        <Statement />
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
  const [q, setQ] = useState('')

  const apply = (e: FormEvent) => {
    e.preventDefault()
    const [kind, id] = destination.split(':')
    onApply({
      type, status, from, to, q: q.trim(),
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
    setQ('')
    onApply({})
  }

  return (
    <div className="px-3 pt-2">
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
          <Field label="Search" name="txSearch" type="search" value={q} placeholder="Reference or description"
            onChange={(e) => setQ(e.target.value)} />
        </div>
        <div className="mb-3 flex flex-wrap gap-2">
          <button type="submit" className={primaryButton}>Apply filters</button>
          <button type="button" className={quietButton} onClick={clear}>Clear</button>
        </div>
      </form>
    </div>
  )
}

function TxList({ filters }: { filters: TxFilters }) {
  const { data, isPending, isError, hasNextPage, fetchNextPage, isFetchingNextPage } = useTransactions(filters)
  const items = data?.pages.flatMap((p) => p.items) ?? []
  return (
    <div className="rounded-[20px] border border-line bg-white">
      <div aria-hidden="true" className="hidden grid-cols-[2rem_minmax(0,2fr)_minmax(0,1fr)_minmax(0,1fr)_9rem] gap-x-4 border-b border-line px-4 py-3 text-xs font-medium uppercase tracking-wide text-muted md:grid">
        <span /><span>Description</span><span>Type</span><span>Date</span><span className="text-right">Amount</span>
      </div>
      {isPending && <p role="status" className="p-4 text-sm text-label">Loading…</p>}
      {isError && <p role="alert" className="p-4 text-sm text-loss">Couldn't load your transactions. Refresh to try again.</p>}
      {data && items.length === 0 && (
        <p className="p-4 text-sm text-label">
          {dirty(filters) ? 'No transactions match these filters.' : 'No transactions yet. They appear here when salary arrives.'}
        </p>
      )}
      <ul aria-label="Transactions">
        {items.map((tx) => <TxRow key={tx.id} tx={tx} />)}
      </ul>
      {hasNextPage && (
        <div className="border-t border-line p-3 text-center">
          <button type="button" disabled={isFetchingNextPage} className={quietButton} onClick={() => fetchNextPage()}>
            {isFetchingNextPage ? 'Loading…' : 'Load more'}
          </button>
        </div>
      )}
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
    <section id="statement-panel" aria-labelledby="statement" className={`${card} scroll-mt-24`}>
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
