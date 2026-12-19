package main

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/shopspring/decimal"
)

func recordRewardLedger(
	ctx context.Context,
	tx *sql.Tx,
	rewardID int64,
	userID int,
	stockID int64,
	quantity decimal.Decimal,
	purchasePrice decimal.Decimal,
) error {

	if !purchasePrice.IsPositive() {
		return fmt.Errorf("purchase price must be positive")
	}

	if !quantity.IsPositive() {
		return fmt.Errorf("stock quantity must be positive")
	}

	stockCost := quantity.Mul(purchasePrice).Round(4)

	if stockCost.IsZero() {
		return fmt.Errorf("stock cost is below minimum monetary precision")
	}

	brokerage := stockCost.Mul(
		decimal.RequireFromString("0.001"),
	).Round(4)

	stt := stockCost.Mul(
		decimal.RequireFromString("0.001"),
	).Round(4)

	regulatoryFees := stockCost.Mul(
		decimal.RequireFromString("0.0001"),
	).Round(4)

	gst := brokerage.Add(regulatoryFees).Mul(
		decimal.RequireFromString("0.18"),
	).Round(4)

	totalFees := brokerage.Add(stt).
		Add(regulatoryFees).
		Add(gst)

	totalCashOutflow := stockCost.Add(totalFees)

	var companyInventoryID int64
	var externalClearingID int64
	var userHoldingsID int64

	err := tx.QueryRowContext(ctx, `
		SELECT stock_account_id
		FROM stock_accounts
		WHERE account_type = 'COMPANY_INVENTORY'
		AND user_id IS NULL
	`).Scan(&companyInventoryID)

	if err != nil {
		return fmt.Errorf("failed to fetch inventory account: %w", err)
	}

	err = tx.QueryRowContext(ctx, `
		SELECT stock_account_id
		FROM stock_accounts
		WHERE account_type = 'EXTERNAL_CLEARING'
		AND user_id IS NULL
	`).Scan(&externalClearingID)

	if err != nil {
		return fmt.Errorf("failed to fetch external clearing account: %w", err)
	}

	err = tx.QueryRowContext(ctx, `
		SELECT stock_account_id
		FROM stock_accounts
		WHERE account_type = 'USER_HOLDINGS'
		AND user_id = $1
	`, userID).Scan(&userHoldingsID)

	if err != nil {
		return fmt.Errorf("failed to fetch user holdings account: %w", err)
	}

	purchaseTransactionID, err := createLedgerTransaction(
		ctx,
		tx,
		rewardID,
		"STOCK_PURCHASE",
		"Simulated stock purchase for user reward",
	)

	if err != nil {
		return fmt.Errorf("failed to create purchase transaction: %w", err)
	}

	purchaseEntries := []struct {
		accountName string
		entryType   string
		amount      decimal.Decimal
	}{
		{"STOCK_INVENTORY", "DEBIT", stockCost},
		{"BROKERAGE_EXPENSE", "DEBIT", brokerage},
		{"STT_EXPENSE", "DEBIT", stt},
		{"GST_EXPENSE", "DEBIT", gst},
		{"REGULATORY_EXPENSE", "DEBIT", regulatoryFees},
		{"CASH", "CREDIT", totalCashOutflow},
	}

	for _, entry := range purchaseEntries {
		err = insertLedgerEntry(
			ctx,
			tx,
			purchaseTransactionID,
			entry.accountName,
			entry.entryType,
			entry.amount,
		)

		if err != nil {
			return fmt.Errorf(
				"failed to insert purchase entry for %s: %w",
				entry.accountName,
				err,
			)
		}
	}

	err = insertStockLedgerEntry(
		ctx,
		tx,
		purchaseTransactionID,
		companyInventoryID,
		stockID,
		"DEBIT",
		quantity,
	)

	if err != nil {
		return fmt.Errorf("failed to debit inventory: %w", err)
	}

	err = insertStockLedgerEntry(
		ctx,
		tx,
		purchaseTransactionID,
		externalClearingID,
		stockID,
		"CREDIT",
		quantity,
	)

	if err != nil {
		return fmt.Errorf("failed to credit external clearing: %w", err)
	}

	rewardTransactionID, err := createLedgerTransaction(
		ctx,
		tx,
		rewardID,
		"STOCK_REWARD",
		"Transfer stock from company inventory to user",
	)

	if err != nil {
		return fmt.Errorf("failed to create reward transaction: %w", err)
	}

	rewardEntries := []struct {
		accountName string
		entryType   string
		amount      decimal.Decimal
	}{
		{"REWARD_EXPENSE", "DEBIT", stockCost},
		{"STOCK_INVENTORY", "CREDIT", stockCost},
	}

	for _, entry := range rewardEntries {
		err = insertLedgerEntry(
			ctx,
			tx,
			rewardTransactionID,
			entry.accountName,
			entry.entryType,
			entry.amount,
		)

		if err != nil {
			return fmt.Errorf(
				"failed to insert reward entry for %s: %w",
				entry.accountName,
				err,
			)
		}
	}

	err = insertStockLedgerEntry(
		ctx,
		tx,
		rewardTransactionID,
		userHoldingsID,
		stockID,
		"DEBIT",
		quantity,
	)

	if err != nil {
		return fmt.Errorf("failed to debit user holdings: %w", err)
	}

	err = insertStockLedgerEntry(
		ctx,
		tx,
		rewardTransactionID,
		companyInventoryID,
		stockID,
		"CREDIT",
		quantity,
	)

	if err != nil {
		return fmt.Errorf("failed to credit company inventory: %w", err)
	}

	err = verifyLedgerBalance(ctx, tx, purchaseTransactionID)

	if err != nil {
		return err
	}

	err = verifyLedgerBalance(ctx, tx, rewardTransactionID)

	if err != nil {
		return err
	}

	return nil
}

func createLedgerTransaction(
	ctx context.Context,
	tx *sql.Tx,
	rewardID int64,
	transactionType string,
	description string,
) (int64, error) {
	var transactionID int64

	err := tx.QueryRowContext(ctx, `
		INSERT INTO ledger_transactions (
			reward_id,
			transaction_type,
			description
		)
		VALUES ($1, $2, $3)
		RETURNING transaction_id
	`, rewardID, transactionType, description).
		Scan(&transactionID)

	return transactionID, err
}

func insertLedgerEntry(
	ctx context.Context,
	tx *sql.Tx,
	transactionID int64,
	accountName string,
	entryType string,
	amount decimal.Decimal,
) error {

	if amount.IsNegative() {
		return fmt.Errorf("ledger amount cannot be negative")
	}

	if amount.IsZero() {
		return nil
	}

	result, err := tx.ExecContext(ctx, `
		INSERT INTO ledger_entries (
			transaction_id,
			account_id,
			entry_type,
			amount
		)
		SELECT $1, account_id, $3, $4
		FROM ledger_accounts
		WHERE account_name = $2
	`,
		transactionID,
		accountName,
		entryType,
		amount,
	)

	if err != nil {
		return err
	}

	rows, err := result.RowsAffected()

	if err != nil {
		return err
	}

	if rows != 1 {
		return fmt.Errorf(
			"ledger account not found: %s", accountName,
		)
	}
	return nil
}
func insertStockLedgerEntry(
	ctx context.Context,
	tx *sql.Tx,
	transactionID int64,
	stockAccountID int64,
	stockID int64,
	entryType string,
	quantity decimal.Decimal,
) error {

	if !quantity.IsPositive() {
		return fmt.Errorf("stock quantity must be positive")
	}

	if entryType != "DEBIT" && entryType != "CREDIT" {
		return fmt.Errorf("invalid entry type: %s", entryType)
	}

	_, err := tx.ExecContext(ctx, `
			INSERT INTO stock_ledger_entries (
				transaction_id,
				stock_account_id,
				stock_id,
				entry_type,
				quantity
			)
			VALUES ($1, $2, $3, $4, $5)
		`,
		transactionID,
		stockAccountID,
		stockID,
		entryType,
		quantity,
	)

	return err
}

func verifyLedgerBalance(
	ctx context.Context,
	tx *sql.Tx,
	transactionID int64,
) error {
	var totalDebit decimal.Decimal
	var totalCredit decimal.Decimal

	err := tx.QueryRowContext(ctx, `
		SELECT
			COALESCE(SUM(CASE WHEN entry_type = 'DEBIT'
				THEN amount ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN entry_type = 'CREDIT'
				THEN amount ELSE 0 END), 0)
		FROM ledger_entries
		WHERE transaction_id = $1
	`, transactionID).Scan(&totalDebit, &totalCredit)

	if err != nil {
		return fmt.Errorf("failed to verify INR balance: %w", err)
	}

	if !totalDebit.IsPositive() || !totalDebit.Equal(totalCredit) {
		return fmt.Errorf(
			"unbalanced or empty INR ledger for transaction %d",
			transactionID,
		)
	}

	var stockCount int
	var unbalancedCount int

	err = tx.QueryRowContext(ctx, `
		SELECT
			COUNT(*),
			COUNT(*) FILTER (WHERE total_debit <> total_credit)
		FROM (
			SELECT
				stock_id,
				SUM(CASE WHEN entry_type = 'DEBIT'
					THEN quantity ELSE 0 END) AS total_debit,
				SUM(CASE WHEN entry_type = 'CREDIT'
					THEN quantity ELSE 0 END) AS total_credit
			FROM stock_ledger_entries
			WHERE transaction_id = $1
			GROUP BY stock_id
		) AS balances
	`, transactionID).Scan(&stockCount, &unbalancedCount)

	if err != nil {
		return fmt.Errorf("failed to verify stock balance: %w", err)
	}

	if stockCount == 0 || unbalancedCount > 0 {
		return fmt.Errorf(
			"unbalanced or empty stock ledger for transaction %d",
			transactionID,
		)
	}
	return nil
}
