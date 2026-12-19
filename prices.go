package main

import (
	"context"
	"fmt"
	"math/rand"
	"time"

	"github.com/shopspring/decimal"
	log "github.com/sirupsen/logrus"
)

type StockPrice struct {
	StockID     int64
	StockSymbol string
	PriceINR    decimal.Decimal
}

func generateStockPrice(
	currentPrice decimal.Decimal,
) decimal.Decimal {

	change := rand.Intn(1001) - 500

	percentage := decimal.NewFromInt(int64(change)).
		Div(decimal.NewFromInt(10000))

	newPrice := currentPrice.Add(
		currentPrice.Mul(percentage),
	)

	return newPrice.Round(4)
}

func refreshStockPrices(ctx context.Context) error {
	query := `
		SELECT
			s.stock_id,
			s.stock_symbol,
			p.price_inr
		FROM stocks s
		LEFT JOIN LATERAL (
			SELECT price_inr
			FROM stock_prices
			WHERE stock_id = s.stock_id
				AND recorded_at <= NOW()
			ORDER BY recorded_at DESC
			LIMIT 1
		) p ON TRUE
		WHERE s.is_active = TRUE
		ORDER BY s.stock_id
	`

	rows, err := db.QueryContext(ctx, query)

	if err != nil {
		return fmt.Errorf("failed to fetch stock prices: %w", err)
	}

	defer rows.Close()

	stocks := make([]StockPrice, 0)

	for rows.Next() {
		var stock StockPrice
		var price decimal.NullDecimal

		err = rows.Scan(
			&stock.StockID,
			&stock.StockSymbol,
			&price,
		)

		if err != nil {
			return fmt.Errorf("failed to scan stock price: %w", err)
		}

		if !price.Valid || !price.Decimal.IsPositive() {
			log.Warnf(
				"Valid starting price unavailable for %s",
				stock.StockSymbol,
			)
			continue
		}

		stock.PriceINR = price.Decimal
		stocks = append(stocks, stock)
	}

	if err = rows.Err(); err != nil {
		return fmt.Errorf("failed to iterate stock prices: %w", err)
	}

	rows.Close()

	tx, err := db.BeginTx(ctx, nil)

	if err != nil {
		return fmt.Errorf("failed to begin price refresh: %w", err)
	}

	defer tx.Rollback()

	recordedAt := time.Now()

	for _, stock := range stocks {

		newPrice := generateStockPrice(stock.PriceINR)

		if !newPrice.IsPositive() {
			return fmt.Errorf(
				"invalid generated price for %s",
				stock.StockSymbol,
			)
		}

		_, err = tx.ExecContext(ctx, `
			INSERT INTO stock_prices (
				stock_id,
				price_inr,
				recorded_at
			)
			VALUES ($1, $2, $3)
		`, stock.StockID, newPrice, recordedAt)
		if err != nil {
			return fmt.Errorf(
				"failed to update price for %s: %w",
				stock.StockSymbol,
				err,
			)
		}
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf(
			"failed to commit stock prices: %w",
			err,
		)
	}

	log.Infof(
		"Successfully refreshed prices for %d stocks",
		len(stocks),
	)

	return nil
}

func startPriceScheduler(ctx context.Context) {

	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			log.Info("Stock price scheduler stopped")
			return

		case <-ticker.C:
			refreshCtx, cancel := context.WithTimeout(
				ctx,
				30*time.Second,
			)

			err := refreshStockPrices(refreshCtx)
			cancel()

			if err != nil {
				log.Errorf("Stock price refresh failed: %v", err)
			}
		}
	}
}
