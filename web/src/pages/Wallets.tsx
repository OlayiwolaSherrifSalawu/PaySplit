import { useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router'
import { useQueryClient } from '@tanstack/react-query'
import { ApiError, errorText } from '../api/client'
import { nairaPattern, nairaPreview } from '../api/money'
import { archiveWallet, createWallet, useWallets, walletCategories, type Wallet } from '../api/wallets'
import { useJumpToHash } from '../components/hooks'
import { AppShell, JumpButton, card, primaryButton, quietButton } from '../components/AppShell'
import { DestinationsHeader } from '../components/DestinationParts'
import { TargetProgress, WalletIcon } from '../components/walletLook'
import { walletLook } from '../components/walletLooks'
import { Alert, Field, SelectField } from '../components/ui'
import { Withdraw } from '../components/Withdraw'
import { ConfirmButton } from '../components/ConfirmButton'

// Wallets (FR-09/10): named pots with an optional target. Creating them is
// allowed before verification; money moves into them from M4's splits.
export default function Wallets() {
  useJumpToHash()
  const { data: wallets, isPending, isError } = useWallets()
  return (
    <AppShell>
      <div className="space-y-6">
        <DestinationsHeader actions={<JumpButton to="new-wallet-form"><span aria-hidden="true">+</span> Create wallet</JumpButton>} />
        <section aria-labelledby="your-wallets">
          <h2 id="your-wallets" className="text-lg font-semibold text-ink">Your wallets</h2>
          {isPending && <p role="status" className="mt-2 text-sm text-label">Loading…</p>}
          {isError && <p role="alert" className="mt-2 text-sm text-loss">Couldn't load your wallets. Refresh to try again.</p>}
          {wallets?.length === 0 && <p className="mt-2 text-sm text-label">No wallets yet. Create one below, like "Rent" or "Savings".</p>}
          <ul className="mt-3 grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
            {wallets?.map((w) => <WalletRow key={w.id} wallet={w} />)}
          </ul>
        </section>
        <NewWallet />
      </div>
    </AppShell>
  )
}

function NewWallet() {
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const [name, setName] = useState('')
  const [category, setCategory] = useState('')
  const [target, setTarget] = useState('')
  const [description, setDescription] = useState('')
  const [fields, setFields] = useState<Record<string, string>>({})
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  // save creates the wallet; with andRule it then opens Splits with this
  // wallet already chosen as the rule's destination (FR-09).
  const save = async (andRule: boolean) => {
    const local: Record<string, string> = {}
    if (!name.trim()) local.name = 'Give the wallet a name'
    if (!category) local.category = 'Choose a category'
    if (target && !nairaPattern.test(target)) local.target = 'Enter a target like 500000 or 500000.50, or leave it empty'
    setFields(local)
    setError(null)
    if (Object.keys(local).length) return
    setBusy(true)
    try {
      const w = await createWallet({ name, category, target, description })
      setName('')
      setCategory('')
      setTarget('')
      setDescription('')
      await queryClient.invalidateQueries({ queryKey: ['wallets'] })
      if (andRule) navigate(`/splits?destination=wallet:${encodeURIComponent(w.id)}`)
    } catch (err) {
      if (err instanceof ApiError && err.fields) setFields(err.fields)
      else setError(errorText(err))
    } finally {
      setBusy(false)
    }
  }

  const submit = (e: FormEvent) => {
    e.preventDefault()
    void save(false)
  }

  return (
    <section id="new-wallet-form" aria-labelledby="new-wallet" className={`${card} scroll-mt-24`}>
      <h2 id="new-wallet" className="text-lg font-semibold text-ink">New wallet</h2>
      <p className="mb-4 mt-1 text-sm text-label">A wallet is a pot inside PaySplit. Split rules fill it from each salary.</p>
      {error && <Alert>{error}</Alert>}
      <form noValidate onSubmit={submit} className="sm:grid sm:grid-cols-2 sm:gap-x-4">
        <Field label="Name" name="walletName" value={name} maxLength={40} error={fields.name}
          onChange={(e) => setName(e.target.value)} />
        <SelectField label="Category" name="walletCategory" value={category} error={fields.category}
          onChange={(e) => setCategory(e.target.value)}>
          <option value="">Choose…</option>
          {Object.entries(walletCategories).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
        </SelectField>
        <Field label="Target (₦, optional)" name="walletTarget" inputMode="decimal" value={target} error={fields.target} hint={nairaPreview(target) ?? undefined}
          placeholder="500000" onChange={(e) => setTarget(e.target.value)} />
        <Field label="Description (optional)" name="walletDescription" value={description} maxLength={200}
          error={fields.description} onChange={(e) => setDescription(e.target.value)} />
        <div className="flex flex-wrap gap-2 sm:col-span-2">
          <button type="submit" disabled={busy} className={primaryButton}>{busy ? 'Saving…' : 'Save wallet'}</button>
          <button type="button" disabled={busy} className={quietButton} onClick={() => void save(true)}>
            Save and create split rule
          </button>
        </div>
      </form>
    </section>
  )
}

function WalletRow({ wallet: w }: { wallet: Wallet }) {
  const queryClient = useQueryClient()
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const archive = async () => {
    setBusy(true)
    setError(null)
    try {
      await archiveWallet(w.id)
      await queryClient.invalidateQueries({ queryKey: ['wallets'] })
    } catch (err) {
      setError(errorText(err))
      setBusy(false)
    }
  }

  return (
    <li className={`flex flex-col rounded-[20px] border border-line bg-gradient-to-b to-white p-5 ${walletLook(w.category).tint}`}>
      <div className="flex items-start gap-3">
        <WalletIcon category={w.category} />
        <div className="min-w-0 flex-1">
          <p className="truncate font-semibold text-ink">
            <Link to={`/wallets/${encodeURIComponent(w.id)}`} className="underline-offset-2 hover:underline focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500">{w.name}</Link>
          </p>
          <p className="text-sm text-label">{walletCategories[w.category] ?? 'Other'}</p>
        </div>
      </div>
      <p className="mt-4 text-xs text-label">Balance</p>
      <p className="text-2xl font-semibold tabular-nums text-ink">₦{w.balance}</p>
      {w.description && <p className="mt-1 text-sm text-label">{w.description}</p>}
      {w.targetKobo !== null && <div className="mt-3"><TargetProgress wallet={w} /></div>}
      {error && <p role="alert" className="mt-2 text-sm text-loss">{error}</p>}
      <div className="mt-auto">
        {w.balanceKobo > 0 && <Withdraw wallet={w} />}
        <div className="mt-3">
          <ConfirmButton verb="Archive" name={w.name} busy={busy} busyText="Archiving…" note="Only an empty wallet can be archived." onConfirm={archive} />
        </div>
      </div>
    </li>
  )
}
