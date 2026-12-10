import { useRef, useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router'
import { useQueryClient } from '@tanstack/react-query'
import { ApiError, errorText } from '../api/client'
import {
  addBeneficiary, beneficiaryCategories, deleteBeneficiary, displayName, maskAccount, resolveAccount, useBanks, useBeneficiaries,
  type Beneficiary,
} from '../api/beneficiaries'
import { useLinkedModal } from '../components/hooks'
import { AppShell, primaryButton, quietButton, tray } from '../components/AppShell'
import { ActivityTable } from '../components/ActivityTable'
import { Modal } from '../components/Modal'
import { tableDate } from '../api/transactions'
import { DestinationsLayout, PlusButton } from '../components/DestinationParts'
import { Alert, authButton, Field, SelectField } from '../components/ui'
import { ConfirmPrompt } from '../components/ConfirmButton'

// Beneficiaries (FR-12/13): bank accounts to pay out to. The customer checks
// the account holder's name with the bank before saving it. Laid out like
// the Figma Wallets tab: a table of accounts, then the transfers to them.
export default function Beneficiaries() {
  const { data: list, isPending, isError } = useBeneficiaries()
  const modal = useLinkedModal('new-beneficiary-form')
  const [said, setSaid] = useState('')
  return (
    <AppShell>
      <DestinationsLayout action={<PlusButton onClick={() => { setSaid(''); modal.show() }}>Add Beneficiary</PlusButton>}>
        {said && <p role="status" className="rounded-2xl border border-[#b7e4c0] bg-gain-bg p-4 text-sm text-gain">{said}</p>}
        <section aria-labelledby="saved" className={tray}>
          <h2 id="saved" className="px-3 py-2 text-lg text-ink sm:px-4 sm:text-xl">All Beneficiaries</h2>
          <div className="overflow-x-auto rounded-[20px] border border-line bg-white">
            <table className="w-full min-w-[760px] text-left text-sm">
              <caption className="sr-only">All Beneficiaries</caption>
              <thead>
                <tr className="border-b border-line text-[13px] text-label">
                  <th scope="col" className="py-3 pl-5 font-normal">Name</th>
                  <th scope="col" className="px-4 py-3 font-normal">Bank</th>
                  <th scope="col" className="px-4 py-3 font-normal">Account Number</th>
                  <th scope="col" className="px-4 py-3 font-normal">Category</th>
                  <th scope="col" className="px-4 py-3 font-normal">Date Added</th>
                  <th scope="col" className="py-3 pl-4 pr-5 text-right font-normal">Action</th>
                </tr>
              </thead>
              <tbody>
                {list?.map((b) => <BeneficiaryRow key={b.id} b={b} />)}
              </tbody>
            </table>
            {isPending && <p role="status" className="p-4 text-sm text-label">Loading…</p>}
            {isError && <p role="alert" className="p-4 text-sm text-loss">Couldn't load your beneficiaries. Refresh to try again.</p>}
            {list?.length === 0 && <p className="p-4 text-sm text-label">No saved accounts yet. Use Add Beneficiary to check and save one.</p>}
          </div>
          {list && list.length > 0 && <p className="px-3 py-3 text-sm text-label sm:px-4">Showing {list.length} {list.length === 1 ? 'account' : 'accounts'}</p>}
        </section>
        <ActivityTable id="transfers" title="All Transfers" limit={10} base={{ type: 'transfer' }} reference paged />
      </DestinationsLayout>
      {modal.open && (
        <Modal title="Add Beneficiary" subtitle="We check the account holder's name with the bank before you save it." onClose={modal.close}>
          <NewBeneficiary onDone={(text) => { modal.close(); setSaid(text) }} />
        </Modal>
      )}
    </AppShell>
  )
}

// wizard: inside the setup checklist, where saving moves on (Next).
export function NewBeneficiary({ onDone, wizard = false }: { onDone: (said: string) => void; wizard?: boolean }) {
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const { data: banks, isError: banksError } = useBanks()
  const [bankCode, setBankCode] = useState('')
  const [number, setNumber] = useState('')
  const [nickname, setNickname] = useState('')
  const [category, setCategory] = useState('')
  const [narration, setNarration] = useState('')
  const [checkedName, setCheckedName] = useState<string | null>(null)
  const [fields, setFields] = useState<Record<string, string>>({})
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  // Any change to the bank or number means the checked name no longer applies.
  const edit = (fn: () => void) => {
    fn()
    setCheckedName(null)
  }

  const fail = (err: unknown) => {
    if (err instanceof ApiError && err.fields) setFields(err.fields)
    else setError(errorText(err))
  }

  const check = async (e: FormEvent) => {
    e.preventDefault()
    const local: Record<string, string> = {}
    if (!bankCode) local.bankCode = 'Choose a bank'
    if (!/^[0-9]{10}$/.test(number.trim())) local.accountNumber = 'Enter the 10-digit account number'
    setFields(local)
    setError(null)
    if (Object.keys(local).length) return
    setBusy(true)
    try {
      setCheckedName((await resolveAccount(bankCode, number.trim())).accountName)
    } catch (err) {
      fail(err)
    } finally {
      setBusy(false)
    }
  }

  // save stores the beneficiary; with andRule it then opens Splits with it
  // already chosen as the rule's destination (FR-12).
  const save = async (andRule: boolean) => {
    if (!category) {
      setFields({ category: 'Choose a category' })
      return
    }
    setBusy(true)
    setError(null)
    setFields({})
    try {
      const b = await addBeneficiary({ bankCode, accountNumber: number.trim(), nickname, category, narration })
      await queryClient.invalidateQueries({ queryKey: ['beneficiaries'] })
      if (andRule) navigate(`/splits?destination=beneficiary:${encodeURIComponent(b.id)}`)
      else onDone(`${displayName(b)} saved.`)
    } catch (err) {
      fail(err)
      setBusy(false)
    }
  }

  return (
    <div className="px-6 pb-6">
      {error && <Alert>{error}</Alert>}
      {banksError && <Alert>Couldn't load the list of banks. Refresh to try again.</Alert>}
      <form noValidate aria-label="New beneficiary" onSubmit={check} className="sm:grid sm:grid-cols-2 sm:gap-x-4">
        <SelectField label="Bank" name="bankCode" data-autofocus value={bankCode} error={fields.bankCode}
          onChange={(e) => edit(() => setBankCode(e.target.value))}>
          <option value="">Choose a bank</option>
          {banks?.map((b) => <option key={b.code} value={b.code}>{b.name}</option>)}
        </SelectField>
        <Field label="Account number" name="accountNumber" inputMode="numeric" maxLength={10} value={number}
          error={fields.accountNumber} onChange={(e) => edit(() => setNumber(e.target.value))} />
        <div className="sm:col-span-2">
          {checkedName === null ? (
            <button type="submit" disabled={busy} className={authButton}>{busy ? 'Checking…' : 'Check account'}</button>
          ) : (
            <div role="status" className="rounded-2xl border border-brand-100 bg-brand-50 p-4">
              <p className="text-sm text-brand-900">Account name: <span className="font-semibold">{checkedName}</span></p>
              <p className="mt-1 text-sm text-brand-900">Is this who you want to pay?</p>
              <div className="mt-3 sm:grid sm:grid-cols-2 sm:gap-x-4">
                <SelectField label="Category" name="beneficiaryCategory" value={category} error={fields.category}
                  onChange={(e) => setCategory(e.target.value)}>
                  <option value="">Choose…</option>
                  {Object.entries(beneficiaryCategories).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
                </SelectField>
                <Field label="Name (optional)" name="beneficiaryNickname" value={nickname} maxLength={60} error={fields.nickname}
                  hint="What you call them, like Mum" onChange={(e) => setNickname(e.target.value)} />
                <Field label="Narration (optional)" name="beneficiaryNarration" value={narration} maxLength={100}
                  error={fields.narration} hint="Shows on their bank statement" onChange={(e) => setNarration(e.target.value)} />
              </div>
              <div className="flex flex-wrap gap-2">
                <button type="button" onClick={() => void save(false)} disabled={busy} className={primaryButton}>
                  {busy ? 'Saving…' : wizard ? 'Next' : 'Save beneficiary'}
                </button>
                {!wizard && (
                  <button type="button" onClick={() => void save(true)} disabled={busy} className={quietButton}>
                    Save and create split rule
                  </button>
                )}
              </div>
            </div>
          )}
        </div>
      </form>
    </div>
  )
}

function BeneficiaryRow({ b }: { b: Beneficiary }) {
  const queryClient = useQueryClient()
  const [shown, setShown] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [asking, setAsking] = useState(false)
  const trigger = useRef<HTMLButtonElement>(null)
  const remove = async () => {
    setBusy(true)
    setError(null)
    try {
      await deleteBeneficiary(b.id)
      await queryClient.invalidateQueries({ queryKey: ['beneficiaries'] })
    } catch (err) {
      setError(errorText(err))
      setBusy(false)
    }
  }
  const name = displayName(b)
  return (
    <>
      <tr className={error || asking ? '' : 'border-b border-line last:border-b-0'}>
        <td className="py-3 pl-5">
          <span className="flex items-center gap-3">
            <span aria-hidden="true" className="grid size-8 shrink-0 place-items-center rounded-full bg-brand-50 text-xs font-semibold text-brand-800">
              {name.trim().charAt(0).toUpperCase()}
            </span>
            <span className="min-w-0">
              <Link to={`/beneficiaries/${encodeURIComponent(b.id)}`} className="block truncate text-ink hover:underline focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500">{name}</Link>
              {b.nickname && <span className="block truncate text-xs text-muted">{b.accountName}</span>}
            </span>
          </span>
        </td>
        <td className="px-4 py-3 text-ink">{b.bankName}</td>
        <td className="whitespace-nowrap px-4 py-3">
          <span className="tabular-nums text-ink">{shown ? b.accountNumber : maskAccount(b.accountNumber)}</span>
          <button type="button" onClick={() => setShown(!shown)} aria-label={`${shown ? 'Hide' : 'Show'} account number for ${name}`}
            className="ml-2 text-sm font-medium text-cta underline-offset-2 hover:underline focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500">
            {shown ? 'Hide' : 'Show'}
          </button>
        </td>
        <td className="px-4 py-3">
          <span className="inline-flex whitespace-nowrap rounded-lg border border-line bg-white px-3 py-1 text-ink shadow-[0px_1px_2px_0px_#1018280d]">{beneficiaryCategories[b.category] ?? 'Other'}</span>
        </td>
        <td className="whitespace-nowrap px-4 py-3 text-ink">{b.createdAt ? tableDate(b.createdAt) : '—'}</td>
        <td className="py-3 pl-4 pr-5 text-right">
          <button ref={trigger} type="button" aria-label={`Remove ${name}`} title="Remove" aria-expanded={asking} disabled={busy}
            onClick={() => setAsking(true)}
            className="inline-grid size-8 place-items-center rounded-lg text-loss hover:bg-tray focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500 disabled:opacity-50">
            <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round">
              <path d="M4 6h16M9 6V4h6v2M6.5 6l1 14h9l1-14M10 10.5v6M14 10.5v6" />
            </svg>
          </button>
        </td>
      </tr>
      {(error || asking) && (
        <tr className="border-b border-line">
          <td colSpan={6} className="px-5 pb-4">
            {error && <p role="alert" className="text-sm text-loss">{error}</p>}
            {asking && (
              <div className="mt-2">
                <ConfirmPrompt verb="Remove" name={name} busy={busy} note="A split rule that pays them will be skipped."
                  onConfirm={() => { setAsking(false); void remove() }}
                  onCancel={() => { setAsking(false); trigger.current?.focus() }} />
              </div>
            )}
          </td>
        </tr>
      )}
    </>
  )
}
