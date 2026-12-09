import { useState, type FormEvent, type ReactNode } from 'react'
import { Link, useNavigate, useParams } from 'react-router'
import { useQueryClient } from '@tanstack/react-query'
import { ApiError, errorText } from '../api/client'
import { nairaPattern, nairaPreview } from '../api/money'
import { archiveWallet, updateWallet, useWallet, useWalletActivity, walletCategories, type Wallet } from '../api/wallets'
import { AppShell, card, PageHeader, primaryButton, quietButton } from '../components/AppShell'
import { TargetProgress, WalletIcon } from '../components/walletLook'
import { walletLook } from '../components/walletLooks'
import { LinkedRule, RecentActivity } from '../components/DestinationParts'
import { Alert, Field, SelectField } from '../components/ui'
import { Withdraw } from '../components/Withdraw'
import { ConfirmButton } from '../components/ConfirmButton'

// WalletDetail (FR-10): one wallet's balance and lifetime totals, its
// target, the rule that fills it, recent activity, and its actions.
export default function WalletDetail() {
  const { id = '' } = useParams()
  const { data: w, isPending, error } = useWallet(id)
  const notFound = error instanceof ApiError && error.status === 404
  const [editing, setEditing] = useState(false)

  return (
    <AppShell width="narrow">
      <div className="space-y-6">
      {!w && (
        <p className="text-sm">
          <Link to="/wallets" className="font-medium text-brand-700 hover:underline">Back to wallets</Link>
        </p>
      )}
      {isPending && <p role="status" className="text-sm text-label">Loading…</p>}
      {notFound && <p className="text-sm text-label">We couldn't find that wallet. It may have been archived.</p>}
      {error && !notFound && <p role="alert" className="text-sm text-loss">Couldn't load this wallet. Refresh to try again.</p>}
      {w && (
        <>
          <div>
            <PageHeader title={w.name} crumbs={[{ to: '/wallets', label: 'Wallets' }, { label: w.name }]} />
            <p className="mt-2 text-sm text-label">{walletCategories[w.category] ?? 'Other'}{w.description && <> · {w.description}</>}</p>
          </div>
          {editing ? <EditWallet wallet={w} onDone={() => setEditing(false)} /> : <Summary wallet={w} onEdit={() => setEditing(true)} />}
          <LinkedRule type="wallet" id={w.id} />
          <RecentActivity title="Recent activity" filters={{ walletId: w.id }} empty="Nothing has moved in or out of this wallet yet." />
        </>
      )}
      </div>
    </AppShell>
  )
}

function Summary({ wallet: w, onEdit }: { wallet: Wallet; onEdit: () => void }) {
  const { data: activity, isError } = useWalletActivity(w.id)
  return (
    <section aria-label="Summary" className={`rounded-[20px] border border-line bg-gradient-to-b to-white p-5 sm:p-6 ${walletLook(w.category).tint}`}>
      <WalletIcon category={w.category} className="mb-4 size-12" />
      {/* Balance = allocated − moved back; the totals come from the ledger. */}
      <ul aria-label="Wallet totals" className="grid gap-4 sm:grid-cols-3">
        <Total label="Balance">₦{w.balance}</Total>
        <Total label="Total allocated">{activity ? `₦${activity.allocated}` : '…'}</Total>
        <Total label="Moved back to salary">{activity ? `₦${activity.movedBack}` : '…'}</Total>
      </ul>
      {isError && <p role="alert" className="mt-2 text-sm text-loss">Couldn't load this wallet's totals. Refresh to try again.</p>}
      {w.targetKobo !== null && <div className="mt-4"><TargetProgress wallet={w} /></div>}
      {w.balanceKobo > 0 && <Withdraw wallet={w} />}
      <div className="mt-4 flex flex-wrap gap-2">
        <button type="button" onClick={onEdit} className={quietButton}>Edit wallet</button>
        <Archive wallet={w} />
      </div>
    </section>
  )
}

function Total({ label, children }: { label: string; children: ReactNode }) {
  return (
    <li>
      <p className="text-sm text-label">{label}</p>
      <p className="text-xl font-semibold tabular-nums text-ink">{children}</p>
    </li>
  )
}

// A wallet's target as the form takes it: plain naira, no commas.
const targetInput = (w: Wallet) => (w.targetKobo === null ? '' : (w.targetKobo / 100).toFixed(2))

function EditWallet({ wallet: w, onDone }: { wallet: Wallet; onDone: () => void }) {
  const queryClient = useQueryClient()
  const [name, setName] = useState(w.name)
  const [category, setCategory] = useState<string>(w.category)
  const [target, setTarget] = useState(() => targetInput(w))
  const [description, setDescription] = useState(w.description)
  const [fields, setFields] = useState<Record<string, string>>({})
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    const local: Record<string, string> = {}
    if (!name.trim()) local.name = 'Give the wallet a name'
    if (target && !nairaPattern.test(target)) local.target = 'Enter a target like 500000 or 500000.50, or leave it empty'
    setFields(local)
    setError(null)
    if (Object.keys(local).length) return
    setBusy(true)
    try {
      await updateWallet(w.id, { name, category, target, description })
      await queryClient.invalidateQueries({ queryKey: ['wallets'] })
      onDone()
    } catch (err) {
      if (err instanceof ApiError && err.fields) setFields(err.fields)
      else setError(errorText(err))
      setBusy(false)
    }
  }

  return (
    <section aria-labelledby="edit-wallet" className={card}>
      <h2 id="edit-wallet" className="mb-4 text-lg font-semibold text-ink">Edit wallet</h2>
      {error && <Alert>{error}</Alert>}
      <form noValidate onSubmit={submit} className="sm:grid sm:grid-cols-2 sm:gap-x-4">
        <Field label="Name" name="walletName" value={name} maxLength={40} error={fields.name} onChange={(e) => setName(e.target.value)} />
        <SelectField label="Category" name="walletCategory" value={category} error={fields.category} onChange={(e) => setCategory(e.target.value)}>
          {Object.entries(walletCategories).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
        </SelectField>
        <Field label="Target (₦, optional)" name="walletTarget" inputMode="decimal" value={target} error={fields.target} hint={nairaPreview(target) ?? undefined}
          onChange={(e) => setTarget(e.target.value)} />
        <Field label="Description (optional)" name="walletDescription" value={description} maxLength={200}
          error={fields.description} onChange={(e) => setDescription(e.target.value)} />
        <div className="flex flex-wrap gap-2 sm:col-span-2">
          <button type="submit" disabled={busy} className={primaryButton}>{busy ? 'Saving…' : 'Save changes'}</button>
          <button type="button" disabled={busy} className={quietButton} onClick={onDone}>Cancel</button>
        </div>
      </form>
    </section>
  )
}

function Archive({ wallet: w }: { wallet: Wallet }) {
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const archive = async () => {
    setBusy(true)
    setError(null)
    try {
      await archiveWallet(w.id)
      await queryClient.invalidateQueries({ queryKey: ['wallets'] })
      navigate('/wallets')
    } catch (err) {
      setError(errorText(err))
      setBusy(false)
    }
  }
  return (
    <>
      <ConfirmButton verb="Archive" name={w.name} busy={busy} busyText="Archiving…" note="Only an empty wallet can be archived." onConfirm={archive} />
      {error && <p role="alert" className="w-full text-sm text-loss">{error}</p>}
    </>
  )
}
