import test from 'node:test'
import assert from 'node:assert/strict'
import { defaultFirstDueDate, sortByDue, summarizeDue, summarizePeriod } from './obligationDue.js'

test('default first due date is one month after the start date', () => {
  assert.equal(defaultFirstDueDate('2026-11-10'), '2026-12-10')
  assert.equal(defaultFirstDueDate('2026-12-15'), '2027-01-15')
  assert.equal(defaultFirstDueDate('2027-01-31'), '2027-02-28')
  assert.equal(defaultFirstDueDate(''), '')
})

test('summary adds open debts and rejects responses without a schedule', () => {
  const debts = [
    { remainingAmount: 500, dueThisMonth: 200, overdueAmount: 100 },
    { remainingAmount: 300, dueThisMonth: 0, overdueAmount: 0 },
    { remainingAmount: 0 },
  ]
  assert.deepEqual(summarizeDue(debts), { amount: 200, overdue: 100, count: 1 })
  assert.equal(summarizeDue([{ remainingAmount: 100 }]), null)
})

test('period total includes paid installments and settled debts', () => {
  const period = { periodStart: '2026-11-25', periodEnd: '2026-12-24' }
  const debts = [
    { ...period, remainingAmount: 500, periodAmount: 200, periodPaid: 50 },
    { ...period, remainingAmount: 0, periodAmount: 100, periodPaid: 100 },
  ]
  assert.deepEqual(summarizePeriod(debts), { amount: 300, paid: 150, start: '2026-11-25', end: '2026-12-24' })
  assert.equal(summarizePeriod([{ remainingAmount: 100 }]), null)
})

test('bills due this month come first, earliest on top', () => {
  const items = [
    { id: 1, dueThisMonth: 0, nextDueDate: '2027-01-01' },
    { id: 2, dueThisMonth: 50, nextDueDate: '2026-12-25' },
    { id: 3 },
    { id: 4, dueThisMonth: 50, nextDueDate: '2026-12-05' },
  ]
  assert.deepEqual(sortByDue(items).map((item) => item.id), [4, 2, 1, 3])
})
