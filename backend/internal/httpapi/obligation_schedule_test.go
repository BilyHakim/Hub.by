package httpapi

import (
	"testing"
	"time"
)

func TestObligationSchedule(t *testing.T) {
	date := func(value string) time.Time {
		parsed, err := time.Parse(time.DateOnly, value)
		if err != nil {
			t.Fatal(err)
		}
		return parsed
	}
	now := time.Date(2026, 12, 22, 3, 0, 0, 0, time.UTC)
	tests := []struct {
		name           string
		original, paid int64
		installments   int
		firstDue, next string
		due, overdue   int64
	}{
		{"starts next month", 300, 0, 3, "2027-01-05", "2027-01-05", 0, 0},
		{"due later this month", 300, 0, 3, "2026-12-25", "2026-12-25", 100, 0},
		{"due today is not late", 300, 0, 3, "2026-12-22", "2026-12-22", 100, 0},
		{"arrears are included", 300, 0, 3, "2026-11-10", "2026-11-10", 200, 200},
		{"paid this month", 300, 200, 3, "2026-11-10", "2027-01-10", 0, 0},
		{"partial payment", 300, 150, 3, "2026-11-10", "2026-12-10", 50, 50},
		{"paid ahead", 300, 200, 3, "2026-12-10", "2027-02-10", 0, 0},
		{"rounded last installment", 100, 0, 3, "2026-10-01", "2026-10-01", 100, 100},
		{"tenor already ended", 300, 100, 3, "2026-01-10", "2026-02-10", 200, 200},
		{"settled", 300, 300, 3, "2026-11-10", "", 0, 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := buildObligationSchedule(test.original, test.paid, test.installments, date(test.firstDue), now)
			next := ""
			if !got.NextDueDate.IsZero() {
				next = got.NextDueDate.Format(time.DateOnly)
			}
			if got.DueThisMonth != test.due || got.Overdue != test.overdue || next != test.next {
				t.Fatalf("due=%d overdue=%d next=%q", got.DueThisMonth, got.Overdue, next)
			}
		})
	}
	// A day that February lacks must come back in March.
	for index, want := range []string{"2027-01-31", "2027-02-28", "2027-03-31"} {
		if got := monthlyDueDate(date("2027-01-31"), index).Format(time.DateOnly); got != want {
			t.Fatalf("index=%d due=%s want=%s", index, got, want)
		}
	}
	// 31 December 18:00 UTC is already January in western Indonesia.
	got := buildObligationSchedule(300, 0, 3, date("2027-01-05"), time.Date(2026, 12, 31, 18, 0, 0, 0, time.UTC))
	if got.DueThisMonth != 100 {
		t.Fatalf("due=%d want=100", got.DueThisMonth)
	}
}

func TestObligationFinancePeriod(t *testing.T) {
	setting := financePeriodSetting{Mode: periodModeFixedDay, StartDay: 25}
	// 24 December 18:00 UTC is already the 25th, the next payday, in western Indonesia.
	for now, want := range map[time.Time]string{
		time.Date(2026, 12, 22, 3, 0, 0, 0, time.UTC):  "2026-11-25 2026-12-25",
		time.Date(2026, 12, 24, 18, 0, 0, 0, time.UTC): "2026-12-25 2027-01-25",
	} {
		period, err := currentObligationPeriod(setting, now)
		if err != nil {
			t.Fatal(err)
		}
		if got := period.Start.Format(time.DateOnly) + " " + period.EndExclusive.Format(time.DateOnly); got != want {
			t.Fatalf("period=%s want=%s", got, want)
		}
	}
	date := func(month time.Month, day int) time.Time { return time.Date(2026, month, day, 0, 0, 0, 0, time.Local) }
	start, end := date(11, 25), date(12, 25)
	tests := []struct {
		name            string
		firstDue        time.Time
		paid            int64
		amount, settled int64
	}{
		{"first day counts", date(11, 25), 0, 100, 0},
		{"next payday does not", date(12, 25), 0, 0, 0},
		{"arrears are left out", date(10, 10), 0, 100, 0},
		{"payment clears arrears first", date(10, 10), 150, 100, 0},
		{"then this period", date(10, 10), 250, 100, 50},
		{"paid ahead stays capped", date(10, 10), 300, 100, 100},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			amount, settled := installmentsBetween(300, test.paid, 3, test.firstDue, start, end)
			if amount != test.amount || settled != test.settled {
				t.Fatalf("amount=%d settled=%d", amount, settled)
			}
		})
	}
}
