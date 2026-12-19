package main

import (
	"context"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	log "github.com/sirupsen/logrus"
)

type HistoricalValue struct {
	Date           string           `json:"date"`
	TotalValueINR  *decimal.Decimal `json:"total_value_inr"`
	PriceAvailable bool             `json:"price_available"`
}

func getHistoricalINR(c *gin.Context) {

	userID, err := strconv.Atoi(c.Param("userId"))

	if err != nil || userID <= 0 {
		c.JSON(400, gin.H{"error": "Invalid user ID"})
		return
	}

	ctx, cancel := context.WithTimeout(
		c.Request.Context(),
		5*time.Second,
	)
	defer cancel()

	var userExists bool

	err = db.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM users WHERE user_id = $1
		)
	`, userID).Scan(&userExists)

	if err != nil {
		log.Errorf("User verification failed: %v", err)
		c.JSON(500, gin.H{"error": "Unable to verify user"})
		return
	}

	if !userExists {
		c.JSON(404, gin.H{"error": "User not found"})
		return
	}

	location, err := time.LoadLocation("Asia/Kolkata")

	if err != nil {
		log.Errorf("Failed to load timezone: %v", err)
		c.JSON(500, gin.H{"error": "Unable to determine date"})
		return
	}

	now := time.Now().In(location)

	startOfToday := time.Date(
		now.Year(),
		now.Month(),
		now.Day(),
		0, 0, 0, 0,
		location,
	)

	query := `
		WITH dates AS (
			SELECT generate_series(
				(
					SELECT MIN(
						(stock_rewarded_at AT TIME ZONE 'Asia/Kolkata')::date
					)
					FROM reward_events
					WHERE user_id = $1
						AND stock_rewarded_at < $2
				)::timestamp,
				(($2::timestamptz AT TIME ZONE 'Asia/Kolkata')::date - 1)::timestamp,
				INTERVAL '1 day'
			)::date AS valuation_date
		),
		daily_holdings AS (
			SELECT
				d.valuation_date,
				r.stock_id,
				SUM(r.stock_quantity) AS total_quantity
			FROM dates d
			JOIN reward_events r
				ON r.user_id = $1
				AND r.stock_rewarded_at <
					((d.valuation_date + 1)::timestamp
						AT TIME ZONE 'Asia/Kolkata')
			GROUP BY d.valuation_date, r.stock_id
		)
		SELECT
			TO_CHAR(h.valuation_date, 'YYYY-MM-DD'),
			CASE
				WHEN COUNT(*) FILTER (WHERE p.price_inr IS NULL) > 0
				THEN NULL
				ELSE SUM(ROUND(h.total_quantity * p.price_inr, 4))
			END AS total_value_inr,
			COUNT(*) FILTER (WHERE p.price_inr IS NULL) = 0
				AS price_available
		FROM daily_holdings h
		LEFT JOIN LATERAL (
			SELECT price_inr
			FROM stock_prices
			WHERE stock_id = h.stock_id
				AND recorded_at <
					((h.valuation_date + 1)::timestamp
						AT TIME ZONE 'Asia/Kolkata')
			ORDER BY recorded_at DESC
			LIMIT 1
		) p ON TRUE
		GROUP BY h.valuation_date
		ORDER BY h.valuation_date
	`

	rows, err := db.QueryContext(ctx, query, userID, startOfToday)

	if err != nil {
		log.Errorf("Historical valuation query failed: %v", err)
		c.JSON(500, gin.H{
			"error": "Unable to fetch historical valuation",
		})
		return
	}

	defer rows.Close()

	history := make([]HistoricalValue, 0)

	for rows.Next() {
		var historical HistoricalValue
		var value decimal.NullDecimal

		err = rows.Scan(
			&historical.Date,
			&value,
			&historical.PriceAvailable,
		)

		if err != nil {
			log.Errorf("Failed to scan historical valuation: %v", err)
			c.JSON(500, gin.H{
				"error": "Unable to read historical valuation",
			})
			return
		}

		if value.Valid {
			historical.TotalValueINR = &value.Decimal
		}

		history = append(history, historical)
	}

	if err = rows.Err(); err != nil {
		log.Errorf("Failed to iterate historical results: %v", err)
		c.JSON(500, gin.H{
			"error": "Unable to read historical valuation",
		})
		return
	}

	c.JSON(200, gin.H{
		"user_id": userID,
		"history": history,
	})
}
