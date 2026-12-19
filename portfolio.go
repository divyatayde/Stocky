package main

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/shopspring/decimal"
)

type PortfolioHolding struct {
	StockSymbol    string          `json:"stock_symbol"`
	TotalQuantity  decimal.Decimal `json:"total_quantity"`
	PriceINR       decimal.Decimal `json:"price_inr"`
	ValueINR       decimal.Decimal `json:"value_inr"`
	PriceUpdatedAt time.Time       `json:"price_updated_at"`
	IsStale        bool            `json:"is_stale"`
}

type PortfolioResult struct {
	Holdings      []PortfolioHolding `json:"holdings"`
	TotalValueINR decimal.Decimal    `json:"total_value_inr"`
	IsStale       bool               `json:"is_stale"`
}

func calculatePortfolio(
	ctx context.Context,
	userID int,
) (PortfolioResult, error) {

	result := PortfolioResult{
		Holdings:      make([]PortfolioHolding, 0),
		TotalValueINR: decimal.Zero,
	}

	rows, err := db.QueryContext(ctx, `
		SELECT
			s.stock_symbol,
			h.total_quantity,
			p.price_inr,
			p.recorded_at
		FROM user_holdings h
		JOIN stocks s ON h.stock_id = s.stock_id
		LEFT JOIN LATERAL (
			SELECT price_inr, recorded_at
			FROM stock_prices
			WHERE stock_id = h.stock_id
				AND recorded_at <= NOW()
			ORDER BY recorded_at DESC
			LIMIT 1
		) p ON TRUE
		WHERE h.user_id = $1
			AND h.total_quantity > 0
		ORDER BY s.stock_symbol
	`, userID)

	if err != nil {
		return result, fmt.Errorf(
			"failed to fetch portfolio: %w", err,
		)
	}

	defer rows.Close()

	for rows.Next() {
		var holding PortfolioHolding
		var price decimal.NullDecimal
		var recordedAt sql.NullTime

		err = rows.Scan(
			&holding.StockSymbol,
			&holding.TotalQuantity,
			&price,
			&recordedAt,
		)

		if err != nil {
			return result, fmt.Errorf(
				"failed to scan portfolio: %w", err,
			)
		}

		if !price.Valid || !recordedAt.Valid {
			return result, fmt.Errorf(
				"price unavailable for %s",
				holding.StockSymbol,
			)
		}

		holding.PriceINR = price.Decimal
		holding.PriceUpdatedAt = recordedAt.Time

		holding.ValueINR = holding.TotalQuantity.
			Mul(holding.PriceINR).
			Round(4)

		holding.IsStale = time.Since(recordedAt.Time) > 2*time.Hour

		if holding.IsStale {
			result.IsStale = true
		}

		result.TotalValueINR = result.TotalValueINR.Add(
			holding.ValueINR,
		)

		result.Holdings = append(result.Holdings, holding)

	}

	if err = rows.Err(); err != nil {
		return result, fmt.Errorf(
			"failed to iterate portfolio: %w", err,
		)
	}

	return result, nil
}
