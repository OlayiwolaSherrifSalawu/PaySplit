import { useState, type FormEvent } from 'react'
import { useNavigate } from 'react-router'
import { useQueryClient } from '@tanstack/react-query'
import { ApiError, errorText } from '../api/client'
import { nairaPattern, nairaPreview } from '../api/money'
import { createWallet, useWallets, walletCategories } from '../api/wallets'
import { useLinkedModal } from '../components/hooks'
import { AppShell } from '../components/AppShell'
import { ActivityTable } from '../components/ActivityTable'
import { DestinationsLayout, PlusButton } from '../components/DestinationParts'
import { WalletCard } from '../components/WalletCard'
import { Alert, authButton, Field, SelectField } from '../components/ui'
import { Modal } from '../components/Modal'

// Wallets (FR-09/10), as the Figma Destinations frame (node 6049:28190):
// a card per wallet with its balance and target, then the activity of all
// wallets. Moving money back to salary and archiving live on each
// wallet's own page ("View wallet"), where its history is.
export default function Wallets() {
  const { data: wallets, isPending, isError } = useWallets()
  const modal = useLinkedModal('new-wallet-form')
  const [said, setSaid] = useState('')
  return (
    <AppShell>
      <DestinationsLayout action={<PlusButton onClick={() => { setSaid(''); modal.show() }}>Create Wallet</PlusButton>}>
        {said && <p role="status" className="rounded-2xl border border-[#b7e4c0] bg-gain-bg p-4 text-sm text-gain">{said}</p>}
        <section aria-labelledby="your-wallets">
          <h2 id="your-wallets" className="sr-only">Your wallets</h2>
          {isPending && <p role="status" className="px-2 text-sm text-label">Loading…</p>}
          {isError && <p role="alert" className="px-2 text-sm text-loss">Couldn't load your wallets. Refresh to try again.</p>}
          {wallets?.length === 0 && (
            <p className="rounded-3xl bg-tray p-6 text-sm text-label">
              No wallets yet. Create one, like "Rent" or "Savings", and a split rule fills it from each salary.
            </p>
          )}
          <ul aria-label="Your wallets" className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
            {wallets?.map((w) => <WalletCard key={w.id} wallet={w} />)}
          </ul>
        </section>
        <ActivityTable id="wallet-activity" title="All Wallet Activity" limit={10} base={{ scope: 'wallets' }} reference paged
          kinds={[{ label: 'All', type: '' }, { label: 'Money in', type: 'wallet_allocation' }, { label: 'Money out', type: 'withdrawal' }]} />
      </DestinationsLayout>
      {modal.open && (
        <Modal title="Create Wallet" subtitle="A wallet is a pot inside PaySplit. Split rules fill it from each salary." onClose={modal.close}>
          <NewWallet onDone={(text) => { modal.close(); setSaid(text) }} />
        </Modal>
      )}
    </AppShell>
  )
}

// wizard: inside the setup checklist, where the one button is Next.
export function NewWallet({ onDone, wizard = false }: { onDone: (said: string) => void; wizard?: boolean }) {
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const [name, setName] = useState('')
  const [category, setCategory] = useState('')
  const [target, setTarget] = useState('')
  const [description, setDescription] = useState('')
  const [fields, setFields] = useState<Record<string, string>>({})
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  // save creates the wallet; with andRule it then opens Split Rules with
  // this wallet already chosen as the rule's destination (FR-09).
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
      await Promise.all([queryClient.invalidateQueries({ queryKey: ['wallets'] }), queryClient.invalidateQueries({ queryKey: ['dashboard'] })])
      if (andRule) navigate(`/splits?destination=wallet:${encodeURIComponent(w.id)}`)
      else onDone(`${w.name} created.`)
    } catch (err) {
      if (err instanceof ApiError && err.fields) setFields(err.fields)
      else setError(errorText(err))
      setBusy(false)
    }
  }

  const submit = (e: FormEvent) => {
    e.preventDefault()
    void save(false)
  }

  return (
    <form noValidate aria-label="New wallet" onSubmit={submit}>
      <div className="px-6">
        {error && <Alert>{error}</Alert>}
        <div className="sm:grid sm:grid-cols-2 sm:gap-x-4">
          <Field label="Name" name="walletName" data-autofocus value={name} maxLength={40} error={fields.name} placeholder="e.g Rent"
            onChange={(e) => setName(e.target.value)} />
          <SelectField label="Category" name="walletCategory" value={category} error={fields.category}
            onChange={(e) => setCategory(e.target.value)}>
            <option value="">Choose…</option>
            {Object.entries(walletCategories).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
          </SelectField>
        </div>
        <Field label="Target (₦, optional)" name="walletTarget" inputMode="decimal" value={target} error={fields.target} hint={nairaPreview(target) ?? undefined}
          placeholder="e.g 500000" onChange={(e) => setTarget(e.target.value)} />
        <Field label="Description (optional)" name="walletDescription" value={description} maxLength={200}
          error={fields.description} onChange={(e) => setDescription(e.target.value)} />
      </div>
      <div className="mt-2 flex flex-col gap-3 border-t border-line px-6 pb-6 pt-6">
        <button type="submit" disabled={busy} className={authButton}>{busy ? 'Saving…' : wizard ? 'Next' : 'Save wallet'}</button>
        {!wizard && <button type="button" disabled={busy} onClick={() => void save(true)}
          className="h-11 rounded-xl text-base font-medium text-cta hover:bg-brand-50 focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500 disabled:opacity-60">
          Save and create split rule
        </button>}
      </div>
    </form>
  )
}
