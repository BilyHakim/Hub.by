package httpapi

import "time"

// Due dates follow Indonesian western time, not the server's zone.
var obligationZone = time.FixedZone("WIB", 7*60*60)

type obligationSchedule struct {
	NextDueDate  time.Time
	DueThisMonth int64
	Overdue      int64
}

// monthlyDueDate keeps the first due day, shortened in months that lack it.
func monthlyDueDate(first time.Time, index int) time.Time {
	month := time.Date(first.Year(), first.Month()+time.Month(index), 1, 0, 0, 0, 0, time.Local)
	return clampedDate(month.Year(), month.Month(), first.Day())
}

// currentObligationPeriod is the workspace's running finance period, such as payday to payday.
func currentObligationPeriod(setting financePeriodSetting, now time.Time) (financePeriod, error) {
	year, month, day := now.In(obligationZone).Date()
	today := time.Date(year, month, day, 0, 0, 0, 0, time.Local)
	return buildFinancePeriod(currentFinancePeriodLabel(today, setting), setting)
}

// installmentsBetween returns what falls due in [start, end) and how much of it
// is already paid. Arrears from earlier periods are not part of the amount.
func installmentsBetween(original, paid int64, installments int, firstDue, start, end time.Time) (amount, settled int64) {
	if installments < 1 {
		return 0, 0
	}
	expected := (original + int64(installments) - 1) / int64(installments)
	from, until := start.Format(time.DateOnly), end.Format(time.DateOnly)
	var scheduled, earlier int64
	for i := 0; i < installments; i++ {
		due := monthlyDueDate(firstDue, i).Format(time.DateOnly)
		if due >= until {
			break
		}
		part := min(expected, original-scheduled)
		scheduled += part
		if due < from {
			earlier += part
		} else {
			amount += part
		}
	}
	return amount, min(max(paid-earlier, 0), amount)
}

// buildObligationSchedule counts payments against the oldest installments first,
// so arrears stay in this month's total and early payments reduce it.
func buildObligationSchedule(original, paid int64, installments int, firstDue, now time.Time) obligationSchedule {
	if original <= paid || installments < 1 {
		return obligationSchedule{}
	}
	expected := (original + int64(installments) - 1) / int64(installments)
	today := now.In(obligationZone).Format(time.DateOnly)
	month := today[:7]
	var scheduled, late int64
	for i := 0; i < installments; i++ {
		due := monthlyDueDate(firstDue, i).Format(time.DateOnly)
		if due[:7] > month {
			break
		}
		amount := min(expected, original-scheduled)
		scheduled += amount
		if due < today {
			late += amount
		}
	}
	return obligationSchedule{
		NextDueDate:  monthlyDueDate(firstDue, int(min(paid/expected, int64(installments-1)))),
		DueThisMonth: max(scheduled-paid, 0),
		Overdue:      max(late-paid, 0),
	}
}
