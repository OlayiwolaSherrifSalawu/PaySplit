import { useEffect, useState, type ReactNode } from 'react'
import { Link, useNavigate } from 'react-router'
import { statusText, signedAmount, txTypeLabel, useTransactions, type Tx, type TxFilters } from '../api/transactions'
import { Pill, Segmented } from './AppShell'

type Kind = 'all' | 'wallet' | 'beneficiary'
const kindType: Record<Kind, string> = { all: '', wallet: 'wallet_allocation', beneficiary: 'transfer' }

// ActivityTable is the Figma transactions table ("Recent Activity &
// Splits" on the dashboard, "Transaction & Splits History" on
// Transactions): a search box, an All / Wallets / Beneficiaries switch, and
// rows with destination, category, date, status and amount.
//
// The Figma rows have checkboxes; nothing acts on a selection, so they're
// left out. Search is sent 300 ms after typing stops, not per letter.
export function ActivityTable({ id, title, limit, filters = {}, reference = false, paged = false, kinds, tools, panel, footer }: {
  id: string
  title: string
  limit: number
  filters?: TxFilters // applied by the page (e.g. Transactions' filter panel)
  reference?: boolean // show the Reference column
  paged?: boolean // previous / next pages instead of only the first
  kinds: [string, string, string] // labels for All / Wallets / Beneficiaries
  tools?: ReactNode // extra buttons beside the switch
  panel?: ReactNode // shown under the toolbar, e.g. more filters
  footer?: ReactNode // shown at the bottom left when not paged
}) {
  const [text, setText] = useState('')
  const [q, setQ] = useState('')
  const [kind, setKind] = useState<Kind>('all')
  useEffect(() => {
    const t = setTimeout(() => setQ(text.trim()), 300)
    return () => clearTimeout(t)
  }, [text])
  const query: TxFilters = { ...filters, limit: String(limit) }
  if (kindType[kind]) query.type = kindType[kind]
  if (q) query.q = q

  return (
    <section aria-labelledby={id} className="rounded-3xl border border-line bg-tray p-2">
      <div className="flex flex-wrap items-center justify-between gap-3 px-3 py-2 sm:px-4">
        <h2 id={id} className="text-lg text-ink sm:text-xl">{title}</h2>
        <div className="flex flex-wrap items-center gap-2">
          <label className="flex h-10 w-full items-center gap-2 rounded-xl border border-line bg-white px-3 text-sm focus-within:ring-2 focus-within:ring-brand-500 sm:w-[146px]">
            <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5 shrink-0 text-muted" fill="none" stroke="currentColor" strokeWidth="1.5">
              <circle cx="11" cy="11" r="7" /><path d="m20 20-3.5-3.5" strokeLinecap="round" />
            </svg>
            <span className="sr-only">Search {title}</span>
            <input type="search" value={text} onChange={(e) => setText(e.target.value)} placeholder="Search"
              className="min-w-0 flex-1 bg-transparent text-ink placeholder:text-muted focus:outline-none" />
          </label>
          <Segmented label="Show" value={kind} onChange={setKind}
            options={[{ value: 'all', label: kinds[0] }, { value: 'wallet', label: kinds[1] }, { value: 'beneficiary', label: kinds[2] }]} />
          {tools}
        </div>
      </div>
      {panel}
      <Rows key={JSON.stringify(query)} query={query} title={title} reference={reference} paged={paged} searching={!!q || kind !== 'all'} footer={footer} />
    </section>
  )
}

function Rows({ query, title, reference, paged, searching, footer }: {
  query: TxFilters; title: string; reference: boolean; paged: boolean; searching: boolean; footer?: ReactNode
}) {
  const navigate = useNavigate()
  const { data, isPending, isError, hasNextPage, fetchNextPage, isFetchingNextPage } = useTransactions(query)
  const [page, setPage] = useState(0)
  const items = data?.pages[paged ? page : 0]?.items ?? []
  const hasNext = paged && (page + 1 < (data?.pages.length ?? 0) || hasNextPage)
  const next = async () => {
    if (page + 1 >= (data?.pages.length ?? 0)) await fetchNextPage()
    setPage((p) => p + 1)
  }
  const filtered = searching || Object.entries(query).some(([k, v]) => k !== 'limit' && v)

  return (
    <>
      <div className="overflow-x-auto rounded-[20px] border border-line bg-white">
        <table className="w-full min-w-[760px] text-left text-sm">
          <caption className="sr-only">{title}</caption>
          <thead>
            <tr className="border-b border-line text-[13px] text-label">
              {reference && <th scope="col" className="py-3 pl-5 font-normal">Reference</th>}
              <th scope="col" className={`py-3 font-normal ${reference ? 'pl-4' : 'pl-5'}`}>Destination / Rule</th>
              <th scope="col" className="px-4 py-3 font-normal">Category</th>
              <th scope="col" className="px-4 py-3 font-normal">Date</th>
              <th scope="col" className="px-4 py-3 font-normal">Status</th>
              <th scope="col" className="px-4 py-3 font-normal">Amount</th>
              <th scope="col" className="w-12 py-3"><span className="sr-only">Details</span></th>
            </tr>
          </thead>
          <tbody>
            {items.map((tx) => {
              const to = `/transactions/${encodeURIComponent(tx.id)}`
              return (
                // The row is clickable for mouse users; the description is
                // the real link, so keyboard and screen readers get one stop.
                <tr key={tx.id} onClick={() => navigate(to)} className="cursor-pointer border-b border-line last:border-b-0 hover:bg-tray">
                  {reference && <td title={tx.reference} className="max-w-[14rem] truncate py-3 pl-5 text-ink">{tx.reference}</td>}
                  <td className={`py-3 ${reference ? 'pl-4' : 'pl-5'}`}>
                    <span className="flex items-center gap-3">
                      <KindIcon tx={tx} />
                      <Link to={to} onClick={(e) => e.stopPropagation()}
                        className="truncate text-ink hover:underline focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500">
                        {tx.description}
                      </Link>
                    </span>
                  </td>
                  <td className="px-4 py-3">
                    <span className="inline-flex whitespace-nowrap rounded-lg border border-line bg-white px-3 py-1 text-ink shadow-[0px_1px_2px_0px_#1018280d]">{txTypeLabel[tx.type]}</span>
                  </td>
                  <td className="whitespace-nowrap px-4 py-3 text-ink">{when(tx.createdAt)}</td>
                  <td className="px-4 py-3"><Pill tone={tone(tx)}>{statusText(tx)}</Pill></td>
                  <td className={`whitespace-nowrap px-4 py-3 tabular-nums ${amountTone(tx)}`}>{signedAmount(tx)}</td>
                  <td className="py-3 pr-4 text-right">
                    <svg aria-hidden="true" viewBox="0 0 24 24" className="ml-auto size-5 text-ink" fill="none" stroke="currentColor" strokeWidth="1.5">
                      <path d="m9 6 6 6-6 6" strokeLinecap="round" strokeLinejoin="round" />
                    </svg>
                  </td>
                </tr>
              )
            })}
          </tbody>
        </table>
        {isPending && <p role="status" className="p-4 text-sm text-label">Loading…</p>}
        {isError && <p role="alert" className="p-4 text-sm text-loss">Couldn't load your transactions. Refresh to try again.</p>}
        {data && items.length === 0 && (
          <p className="p-4 text-sm text-label">
            {filtered ? 'No transactions match these filters.' : 'No transactions yet. They appear here when salary arrives.'}
          </p>
        )}
      </div>
      <div className="flex flex-wrap items-center justify-between gap-3 px-3 py-3 text-sm text-label sm:px-4">
        {paged ? (
          <>
            <p>{items.length > 0 ? `Showing ${items.length} ${items.length === 1 ? 'entry' : 'entries'} on page ${page + 1}` : ''}</p>
            <nav aria-label="Pages" className="flex items-center gap-2">
              <PageButton label="Previous page" disabled={page === 0} onClick={() => setPage((p) => p - 1)} flip />
              <span aria-current="page" className="grid size-8 place-items-center rounded-full bg-ink text-sm text-white">
                <span className="sr-only">Page </span>{page + 1}
              </span>
              <PageButton label="Next page" disabled={!hasNext || isFetchingNextPage} onClick={next} />
            </nav>
          </>
        ) : footer}
      </div>
    </>
  )
}

function PageButton({ label, disabled, onClick, flip = false }: { label: string; disabled: boolean; onClick: () => void; flip?: boolean }) {
  return (
    <button type="button" aria-label={label} disabled={disabled} onClick={onClick}
      className="grid size-8 place-items-center rounded-full bg-[#f1f1f1] text-ink hover:bg-line focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500 disabled:bg-transparent disabled:text-muted">
      <svg aria-hidden="true" viewBox="0 0 24 24" className={`size-4 ${flip ? 'rotate-180' : ''}`} fill="none" stroke="currentColor" strokeWidth="2">
        <path d="m9 6 6 6-6 6" strokeLinecap="round" strokeLinejoin="round" />
      </svg>
    </button>
  )
}

const tone = (tx: Tx) => (tx.status === 'failed' || tx.status === 'reversed' ? 'loss' : tx.status === 'pending' ? 'wait' : 'gain')
// Money in is green, out is red, between your own accounts is blue. The
// sign is always shown too, so colour is never the only cue.
const amountTone = (tx: Tx) => (tx.direction === 'in' ? 'text-gain' : tx.direction === 'out' ? 'text-loss' : 'text-cta')

// "Nov 21, 2025 | 12:00PM", Lagos time, as in the Figma.
function when(iso: string) {
  const d = new Date(iso)
  const day = d.toLocaleDateString('en-US', { month: 'short', day: 'numeric', year: 'numeric', timeZone: 'Africa/Lagos' })
  const time = d.toLocaleTimeString('en-US', { hour: 'numeric', minute: '2-digit', timeZone: 'Africa/Lagos' }).replace(' ', '')
  return `${day} | ${time}`
}

// KindIcon is the Figma's small round arrow beside each destination.
function KindIcon({ tx }: { tx: Tx }) {
  const look = tx.direction === 'in' ? 'bg-gain-bg text-gain' : tx.direction === 'out' ? 'bg-loss-bg text-loss' : 'bg-brand-50 text-cta'
  return (
    <span aria-hidden="true" className={`grid size-6 shrink-0 place-items-center rounded-full ${look}`}>
      <svg viewBox="0 0 24 24" className="size-3.5" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round">
        {tx.direction === 'in' ? <path d="M12 19V5M5 12l7-7 7 7" /> : tx.direction === 'out' ? <path d="M12 5v14M19 12l-7 7-7-7" /> : <path d="M4 9h14l-4-4M20 15H6l4 4" />}
      </svg>
    </span>
  )
}
