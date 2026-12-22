package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type obligationInput struct {
	Type             string `json:"type"`
	Name             string `json:"name"`
	Platform         string `json:"platform"`
	OriginalAmount   int64  `json:"originalAmount"`
	InstallmentCount int    `json:"installmentCount"`
	StartDate        string `json:"startDate"`
	FirstDueDate     string `json:"firstDueDate"` // empty: one month after StartDate
	Notes            string `json:"notes"`
	FundingAccountID int64  `json:"fundingAccountId"`
}

type obligationPaymentInput struct {
	Amount    int64           `json:"amount"`
	PaidAt    string          `json:"paidAt"`
	Notes     string          `json:"notes"`
	AccountID int64           `json:"accountId"`
	Sources   []paymentSource `json:"sources"`
}

type paymentSource struct {
	AccountID int64 `json:"accountId"`
	Amount    int64 `json:"amount"`
}

func (input obligationPaymentInput) paymentSources() ([]paymentSource, error) {
	if input.Amount <= 0 {
		return nil, errors.New("Nominal pembayaran harus lebih dari nol.")
	}
	sources := input.Sources
	if len(sources) == 0 {
		sources = []paymentSource{{AccountID: input.AccountID, Amount: input.Amount}}
	} else if input.AccountID != 0 {
		return nil, errors.New("Gunakan satu rekening atau rincian sumber dana, bukan keduanya.")
	}
	remaining := input.Amount
	seen := make(map[int64]bool)
	for _, source := range sources {
		if source.AccountID <= 0 || source.Amount <= 0 {
			return nil, errors.New("Setiap sumber dana wajib memiliki rekening dan nominal positif.")
		}
		if seen[source.AccountID] {
			return nil, errors.New("Pilih dompet yang berbeda untuk setiap sumber dana.")
		}
		seen[source.AccountID] = true
		// Subtraction avoids overflow when validating untrusted amounts.
		if source.Amount > remaining {
			return nil, errors.New("Total sumber dana harus sama dengan nominal pembayaran.")
		}
		remaining -= source.Amount
	}
	if remaining != 0 {
		return nil, errors.New("Total sumber dana harus sama dengan nominal pembayaran.")
	}
	return sources, nil
}

func (api *API) listObligations(w http.ResponseWriter, r *http.Request) {
	workspaceID, err := api.currentWorkspaceID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to resolve active workspace")
		return
	}
	setting, err := api.financePeriodSetting(r.Context(), workspaceID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load finance period setting")
		return
	}
	period, err := currentObligationPeriod(setting, time.Now())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to resolve finance period")
		return
	}
	rows, err := api.db.Query(r.Context(), `
		SELECT o.id,o.type,o.name,o.platform,o.original_amount,o.installment_count,
		       o.start_date,o.first_due_date,o.notes,o.funding_account_id,
		       COALESCE(SUM(p.amount),0)::bigint,COUNT(p.id)::int,
		       (ARRAY_AGG(p.id ORDER BY p.paid_at DESC,p.id DESC) FILTER (WHERE p.id IS NOT NULL))[1],
		       MAX(p.paid_at)
		FROM obligations o
		LEFT JOIN obligation_payments p ON p.obligation_id=o.id
		WHERE o.workspace_id=$1
		GROUP BY o.id
		ORDER BY (COALESCE(SUM(p.amount),0) < o.original_amount) DESC,o.start_date DESC,o.id DESC
	`, workspaceID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load obligations")
		return
	}
	defer rows.Close()
	items := make([]envelope, 0)
	for rows.Next() {
		var id, original, paid int64
		var kind, name, platform, notes string
		var installments, paymentCount int
		var start time.Time
		var lastPaymentID, fundingAccountID sql.NullInt64
		var lastPaidAt, firstDueDate sql.NullTime
		if err := rows.Scan(&id, &kind, &name, &platform, &original, &installments, &start, &firstDueDate, &notes, &fundingAccountID, &paid, &paymentCount, &lastPaymentID, &lastPaidAt); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to read obligations")
			return
		}
		remaining := max(original-paid, 0)
		progress := ratio(min(paid, original), original)
		expected := (original + int64(installments) - 1) / int64(installments)
		item := envelope{
			"id": id, "type": kind, "name": name, "platform": platform,
			"originalAmount": original, "installmentCount": installments,
			"startDate": start.Format("2006-01-02"), "notes": notes,
			"paidAmount": paid, "remainingAmount": remaining, "progress": progress,
			"paymentCount": paymentCount, "expectedInstallment": expected,
			"lastPaymentId": nil,
		}
		if kind == "debt" {
			firstDue := monthlyDueDate(start, 1)
			if firstDueDate.Valid {
				firstDue = firstDueDate.Time
			}
			schedule := buildObligationSchedule(original, paid, installments, firstDue, time.Now())
			item["firstDueDate"] = firstDue.Format(time.DateOnly)
			item["dueThisMonth"] = schedule.DueThisMonth
			item["overdueAmount"] = schedule.Overdue
			item["periodAmount"], item["periodPaid"] = installmentsBetween(original, paid, installments, firstDue, period.Start, period.EndExclusive)
			item["periodStart"] = period.Start.Format(time.DateOnly)
			item["periodEnd"] = period.EndInclusive.Format(time.DateOnly)
			if !schedule.NextDueDate.IsZero() {
				item["nextDueDate"] = schedule.NextDueDate.Format(time.DateOnly)
			}
		}
		if fundingAccountID.Valid {
			item["fundingAccountId"] = fundingAccountID.Int64
		}
		if lastPaymentID.Valid {
			item["lastPaymentId"] = lastPaymentID.Int64
		}
		if lastPaidAt.Valid {
			item["lastPaidAt"] = lastPaidAt.Time.Format("2006-01-02")
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to read obligations")
		return
	}
	writeJSON(w, http.StatusOK, envelope{"data": items})
}

func (api *API) createObligation(w http.ResponseWriter, r *http.Request) {
	workspaceID, err := api.currentWorkspaceID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to resolve active workspace")
		return
	}
	var input obligationInput
	start, ok := decodeObligationInput(r, &input)
	if !ok || input.FundingAccountID < 0 || (input.Type != "receivable" && input.FundingAccountID != 0) {
		writeError(w, http.StatusUnprocessableEntity, "invalid debt or receivable values")
		return
	}
	var id int64
	err = api.db.QueryRow(r.Context(), `
		WITH debited AS (
			UPDATE accounts SET current_balance=current_balance-$5,updated_at=now()
			WHERE id=$9 AND workspace_id=$1 AND kind IN ('cash','bank','ewallet')
			RETURNING id
		)
		INSERT INTO obligations(workspace_id,type,name,platform,original_amount,installment_count,start_date,notes,funding_account_id,first_due_date)
		SELECT $1,$2,$3,$4,$5,$6,$7,$8,(SELECT id FROM debited),NULLIF($10,'')::date
		WHERE $9::bigint=0 OR EXISTS (SELECT 1 FROM debited)
		RETURNING id
	`, workspaceID, input.Type, input.Name, input.Platform, input.OriginalAmount, input.InstallmentCount, start, input.Notes, input.FundingAccountID, input.FirstDueDate).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusUnprocessableEntity, "Pilih rekening kas, bank, atau e-wallet di ruang kerja aktif.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create obligation")
		return
	}
	writeJSON(w, http.StatusCreated, envelope{"data": envelope{"id": id}})
}

func (api *API) updateObligation(w http.ResponseWriter, r *http.Request) {
	workspaceID, id, ok := api.obligationIdentity(w, r)
	if !ok {
		return
	}
	var input obligationInput
	start, valid := decodeObligationInput(r, &input)
	if !valid || input.FundingAccountID != 0 {
		writeError(w, http.StatusUnprocessableEntity, "invalid debt or receivable values")
		return
	}
	ctx := r.Context()
	tx, err := api.db.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update obligation")
		return
	}
	defer tx.Rollback(ctx)

	var fundingAccountID sql.NullInt64
	var original int64
	err = tx.QueryRow(ctx, `
		SELECT funding_account_id,original_amount FROM obligations
		WHERE id=$1 AND workspace_id=$2 FOR UPDATE
	`, id, workspaceID).Scan(&fundingAccountID, &original)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "obligation not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load obligation")
		return
	}
	result, err := tx.Exec(ctx, `
		UPDATE obligations SET type=$1,name=$2,platform=$3,original_amount=$4,
		       installment_count=$5,start_date=$6,notes=$7,updated_at=now(),
		       funding_account_id=CASE WHEN $1='receivable' THEN funding_account_id END,
		       first_due_date=COALESCE(NULLIF($10,'')::date,first_due_date)
		WHERE id=$8 AND workspace_id=$9
		  AND $4 >= (SELECT COALESCE(SUM(amount),0) FROM obligation_payments WHERE obligation_id=$8)
	`, input.Type, input.Name, input.Platform, input.OriginalAmount, input.InstallmentCount, start, input.Notes, id, workspaceID, input.FirstDueDate)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update obligation")
		return
	}
	if result.RowsAffected() == 0 {
		writeError(w, http.StatusUnprocessableEntity, "Nilai awal tidak boleh kurang dari total pembayaran yang sudah dicatat.")
		return
	}
	if fundingAccountID.Valid {
		delta := original
		if input.Type == "receivable" {
			delta -= input.OriginalAmount
		}
		if delta != 0 {
			_, err = tx.Exec(ctx, `UPDATE accounts SET current_balance=current_balance+$1,updated_at=now() WHERE id=$2 AND workspace_id=$3`, delta, fundingAccountID.Int64, workspaceID)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "failed to update funding account")
				return
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to commit obligation update")
		return
	}
	writeJSON(w, http.StatusOK, envelope{"data": envelope{"id": id}})
}

func (api *API) deleteObligation(w http.ResponseWriter, r *http.Request) {
	workspaceID, id, ok := api.obligationIdentity(w, r)
	if !ok {
		return
	}
	tx, err := api.db.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to start obligation removal")
		return
	}
	defer tx.Rollback(r.Context())

	var lockedID int64
	err = tx.QueryRow(r.Context(), `SELECT id FROM obligations WHERE id=$1 AND workspace_id=$2 FOR UPDATE`, id, workspaceID).Scan(&lockedID)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "obligation not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load obligation")
		return
	}
	err = removeObligationTransactions(r.Context(), tx, workspaceID, id, 0)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to remove obligation transactions")
		return
	}
	result, err := tx.Exec(r.Context(), `DELETE FROM obligations WHERE id=$1 AND workspace_id=$2`, id, workspaceID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete obligation")
		return
	}
	if result.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "obligation not found")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to commit obligation removal")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (api *API) createObligationPayment(w http.ResponseWriter, r *http.Request) {
	workspaceID, id, ok := api.obligationIdentity(w, r)
	if !ok {
		return
	}
	var input obligationPaymentInput
	if decodeJSON(r, &input) != nil {
		writeError(w, http.StatusUnprocessableEntity, "positive payment amount and payment account are required")
		return
	}
	sources, err := input.paymentSources()
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	paidAt, err := time.Parse("2006-01-02", input.PaidAt)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "paidAt must use YYYY-MM-DD")
		return
	}
	tx, err := api.db.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to start payment")
		return
	}
	defer tx.Rollback(r.Context())

	var obligationType, obligationName string
	var remaining int64
	err = tx.QueryRow(r.Context(), `
		SELECT o.type,o.name,o.original_amount
		FROM obligations o WHERE o.id=$1 AND o.workspace_id=$2 FOR UPDATE
	`, id, workspaceID).Scan(&obligationType, &obligationName, &remaining)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "obligation not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load obligation")
		return
	}
	// Read payments after acquiring the obligation lock so a concurrent payment
	// that just committed is included in this statement's snapshot.
	var paid int64
	if err = tx.QueryRow(r.Context(), `SELECT COALESCE(SUM(amount),0)::bigint FROM obligation_payments WHERE obligation_id=$1`, id).Scan(&paid); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load payment total")
		return
	}
	remaining -= paid
	if input.Amount > remaining {
		writeError(w, http.StatusUnprocessableEntity, "payment exceeds the remaining amount")
		return
	}

	transactionType := "expense"
	preferredCategory := "Cicilan"
	description := "Pembayaran " + obligationName
	isDebtPayment := true
	if obligationType == "receivable" {
		transactionType = "income"
		preferredCategory = "Penerimaan piutang"
		description = "Penerimaan " + obligationName
		isDebtPayment = false
	}
	var categoryID int64
	err = tx.QueryRow(r.Context(), `
		SELECT id FROM categories
		WHERE workspace_id=$1 AND type=$2
		ORDER BY CASE WHEN name=$3 THEN 0 ELSE 1 END,id LIMIT 1
	`, workspaceID, transactionType, preferredCategory).Scan(&categoryID)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusUnprocessableEntity, "no matching transaction category is available")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to resolve payment category")
		return
	}

	var paymentID int64
	err = tx.QueryRow(r.Context(), `
		INSERT INTO obligation_payments(obligation_id,amount,paid_at,notes)
		VALUES($1,$2,$3,$4) RETURNING id
	`, id, input.Amount, paidAt, strings.TrimSpace(input.Notes)).Scan(&paymentID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to record payment")
		return
	}
	// Lock wallets in a stable order for concurrent split payments.
	sort.Slice(sources, func(i, j int) bool { return sources[i].AccountID < sources[j].AccountID })
	results := make([]envelope, 0, len(sources))
	for _, source := range sources {
		var transactionID, balance int64
		err = tx.QueryRow(r.Context(), `
		WITH inserted AS (
			INSERT INTO transactions(workspace_id,type,category_id,account_id,amount,description,occurred_at,is_debt_payment)
			SELECT $1,$2,$3,a.id,$5,$6,$7,$8 FROM accounts a
			WHERE a.id=$4 AND a.workspace_id=$1 AND a.kind IN ('cash','bank','ewallet')
			RETURNING id,account_id,type,amount
		), updated AS (
			UPDATE accounts a
			SET current_balance=a.current_balance+CASE WHEN i.type='income' THEN i.amount ELSE -i.amount END,
			    updated_at=now()
			FROM inserted i WHERE a.id=i.account_id AND a.workspace_id=$1
			RETURNING i.id,a.current_balance
		)
		SELECT id,current_balance FROM updated
	`, workspaceID, transactionType, categoryID, source.AccountID, source.Amount, description, paidAt, isDebtPayment).Scan(&transactionID, &balance)
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusUnprocessableEntity, "payment account must be a cash, bank, or e-wallet account in the active workspace")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to create payment transaction")
			return
		}

		if _, err = tx.Exec(r.Context(), `INSERT INTO obligation_payment_transactions(payment_id,transaction_id) VALUES($1,$2)`, paymentID, transactionID); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to link payment transaction")
			return
		}
		results = append(results, envelope{"accountId": source.AccountID, "amount": source.Amount, "transactionId": transactionID, "accountBalance": balance})
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to commit payment")
		return
	}
	result := envelope{"id": paymentID, "sources": results}
	if len(results) == 1 {
		result["transactionId"] = results[0]["transactionId"]
		result["accountBalance"] = results[0]["accountBalance"]
	}
	writeJSON(w, http.StatusCreated, envelope{"data": result})
}

func (api *API) deleteObligationPayment(w http.ResponseWriter, r *http.Request) {
	workspaceID, err := api.currentWorkspaceID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to resolve active workspace")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid payment id")
		return
	}
	tx, err := api.db.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to start payment removal")
		return
	}
	defer tx.Rollback(r.Context())

	var obligationID int64
	err = tx.QueryRow(r.Context(), `
  SELECT o.id FROM obligations o JOIN obligation_payments p ON p.obligation_id=o.id
  WHERE p.id=$1 AND o.workspace_id=$2 FOR UPDATE OF o,p
 `, id, workspaceID).Scan(&obligationID)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "payment not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load payment")
		return
	}
	if err = removeObligationTransactions(r.Context(), tx, workspaceID, obligationID, id); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to restore payment accounts")
		return
	}
	if _, err = tx.Exec(r.Context(), `DELETE FROM obligation_payments WHERE id=$1`, id); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete payment")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to commit payment removal")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// paymentID=0 removes all funding transactions for an obligation.
func removeObligationTransactions(ctx context.Context, tx pgx.Tx, workspaceID, obligationID, paymentID int64) error {
	_, err := tx.Exec(ctx, `
  WITH unlinked AS (
   DELETE FROM obligation_payment_transactions l USING obligation_payments p
   WHERE l.payment_id=p.id AND p.obligation_id=$1 AND ($3::bigint=0 OR p.id=$3)
   RETURNING l.transaction_id
  ), removed AS (
   DELETE FROM transactions t USING unlinked l
   WHERE t.id=l.transaction_id AND t.workspace_id=$2
   RETURNING t.account_id,t.type,t.amount
  ), changes AS (
   SELECT account_id,SUM(delta)::bigint AS delta FROM (
    SELECT account_id,CASE WHEN type='income' THEN amount ELSE -amount END AS delta FROM removed
    UNION ALL
    SELECT funding_account_id,-original_amount FROM obligations
    WHERE $3::bigint=0 AND id=$1 AND workspace_id=$2 AND funding_account_id IS NOT NULL
   ) entries GROUP BY account_id
  )
  UPDATE accounts a SET current_balance=a.current_balance-c.delta,updated_at=now()
  FROM changes c WHERE a.id=c.account_id AND a.workspace_id=$2
 `, obligationID, workspaceID, paymentID)
	return err
}

func decodeObligationInput(r *http.Request, input *obligationInput) (time.Time, bool) {
	if decodeJSON(r, input) != nil {
		return time.Time{}, false
	}
	input.Name = strings.TrimSpace(input.Name)
	input.Platform = strings.TrimSpace(input.Platform)
	input.Notes = strings.TrimSpace(input.Notes)
	start, err := time.Parse("2006-01-02", input.StartDate)
	if input.FirstDueDate != "" {
		due, dueErr := time.Parse("2006-01-02", input.FirstDueDate)
		if dueErr != nil || due.Before(start) {
			return time.Time{}, false
		}
	}
	validType := input.Type == "debt" || input.Type == "receivable"
	return start, err == nil && validType && input.Name != "" && input.OriginalAmount > 0 &&
		input.InstallmentCount >= 1 && input.InstallmentCount <= 360
}

func (api *API) obligationIdentity(w http.ResponseWriter, r *http.Request) (int64, int64, bool) {
	workspaceID, err := api.currentWorkspaceID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to resolve active workspace")
		return 0, 0, false
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid obligation id")
		return 0, 0, false
	}
	return workspaceID, id, true
}
