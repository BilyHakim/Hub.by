const pad = (value) => String(value).padStart(2, '0')

// Mirrors the backend default: same day next month, shortened when that month lacks it.
export function defaultFirstDueDate(startDate) {
  const [year, month, day] = String(startDate).split('-').map(Number)
  if (!year || !month || !day) return ''
  const next = new Date(Date.UTC(year, month, 1))
  const lastDay = new Date(Date.UTC(year, month + 1, 0)).getUTCDate()
  return `${next.getUTCFullYear()}-${pad(next.getUTCMonth() + 1)}-${pad(Math.min(day, lastDay))}`
}

export function summarizeDue(debts) {
  const open = debts.filter((item) => item.remainingAmount > 0)
  // An API without the schedule fields must not read as "nothing to pay".
  if (open.some((item) => item.dueThisMonth === undefined)) return null
  return {
    amount: open.reduce((sum, item) => sum + item.dueThisMonth, 0),
    overdue: open.reduce((sum, item) => sum + item.overdueAmount, 0),
    count: open.filter((item) => item.dueThisMonth > 0).length,
  }
}

// The whole bill of the running finance period, paid or not.
export function summarizePeriod(debts) {
  // Settled debts still count: their installment belonged to this period.
  if (debts.some((item) => item.periodAmount === undefined)) return null
  return {
    amount: debts.reduce((sum, item) => sum + item.periodAmount, 0),
    paid: debts.reduce((sum, item) => sum + item.periodPaid, 0),
    start: debts[0]?.periodStart,
    end: debts[0]?.periodEnd,
  }
}

// Bills due this month come first, earliest date on top; the rest keep their order.
export function sortByDue(items) {
  const rank = (item) => (item.dueThisMonth > 0 ? item.nextDueDate : '9999-99-99')
  return [...items].sort((a, b) => rank(a).localeCompare(rank(b)))
}
