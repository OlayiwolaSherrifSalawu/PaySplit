import { useState, type FormEvent } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { errorText } from '../api/client'
import { formatDate, setSalaryDay, useSalarySchedule } from '../api/salary'
import { card } from './AppShell'
import { SelectField } from './ui'

// SalaryDayCard sets the expected salary day (FR-08). It's configuration, so it's
// allowed before verification; the server works out the next date.
export function SalaryDayCard() {
  const queryClient = useQueryClient()
  const { data: schedule } = useSalarySchedule()
  const [picked, setPicked] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const day = picked ?? (schedule?.day ? String(schedule.day) : '')

  const save = async (e: FormEvent) => {
    e.preventDefault()
    if (!day) {
      setError('Choose the day your salary usually arrives')
      return
    }
    setBusy(true)
    setError(null)
    try {
      queryClient.setQueryData(['salary-schedule'], await setSalaryDay(Number(day)))
      setPicked(null)
    } catch (err) {
      setError(errorText(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <section aria-labelledby="salary" className={card}>
      <h2 id="salary" className="text-lg font-semibold text-slate-900">Expected salary day</h2>
      <p className="mt-1 mb-4 text-sm text-slate-600">
        If a month is shorter than your day (for example the 31st), we expect it on the last day of that month.
      </p>
      <form noValidate onSubmit={save} className="sm:flex sm:items-end sm:gap-3">
        <div className="sm:w-48">
          <SelectField label="Salary day" name="salaryDay" value={day} error={error ?? undefined}
            onChange={(e) => setPicked(e.target.value)}>
            <option value="">Choose a day</option>
            {Array.from({ length: 31 }, (_, i) => (
              <option key={i + 1} value={String(i + 1)}>{i + 1}</option>
            ))}
          </SelectField>
        </div>
        <button type="submit" disabled={busy}
          className="mb-4 rounded-md bg-emerald-700 px-4 py-2 font-medium text-white hover:bg-emerald-800 focus:outline-none focus-visible:ring-2 focus-visible:ring-emerald-600 focus-visible:ring-offset-2 disabled:opacity-60">
          {busy ? 'Saving…' : 'Save salary day'}
        </button>
      </form>
      {schedule?.nextExpectedDate && (
        <p className="text-sm text-slate-700">Next expected salary: {formatDate(schedule.nextExpectedDate)} (estimate)</p>
      )}
    </section>
  )
}
