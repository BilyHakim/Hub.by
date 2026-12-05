-- +goose Up

ALTER TABLE obligations
    ADD COLUMN funding_account_id BIGINT REFERENCES accounts(id) DEFERRABLE INITIALLY DEFERRED,
    ADD CONSTRAINT obligations_funding_requires_receivable CHECK (funding_account_id IS NULL OR type = 'receivable');

CREATE INDEX obligations_funding_account_idx ON obligations(funding_account_id) WHERE funding_account_id IS NOT NULL;

-- +goose Down

UPDATE accounts a
SET current_balance=a.current_balance+funding.amount,updated_at=now()
FROM (
    SELECT funding_account_id,SUM(original_amount)::bigint AS amount
    FROM obligations WHERE funding_account_id IS NOT NULL GROUP BY funding_account_id
) funding WHERE a.id=funding.funding_account_id;

DROP INDEX obligations_funding_account_idx;
ALTER TABLE obligations DROP CONSTRAINT obligations_funding_requires_receivable, DROP COLUMN funding_account_id;
