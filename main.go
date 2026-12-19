package main

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	log "github.com/sirupsen/logrus"
)

type RewardRequest struct {
	UserID          int             `json:"user_id"`
	StockSymbol     string          `json:"stock_symbol"`
	StockQuantity   decimal.Decimal `json:"stock_quantity"`
	StockRewardedAt time.Time       `json:"stock_rewarded_at"`
}

type StockReward struct {
	RewardID        int64           `json:"reward_id"`
	StockSymbol     string          `json:"stock_symbol"`
	StockQuantity   decimal.Decimal `json:"stock_quantity"`
	StockRewardedAt time.Time       `json:"stock_rewarded_at"`
}

type StockSummary struct {
	StockSymbol   string          `json:"stock_symbol"`
	TotalQuantity decimal.Decimal `json:"total_quantity"`
}

var db *sql.DB

func main() {

	var err error

	db, err = connectDB()

	if err != nil {
		log.Fatal("Database connection failed")
	}

	defer db.Close()
	log.Info("Database connected successfully")

	schedulerCtx, schedulerCancel := context.WithCancel(
		context.Background(),
	)
	defer schedulerCancel()

	refreshCtx, refreshCancel := context.WithTimeout(
		schedulerCtx,
		30*time.Second,
	)

	err = refreshStockPrices(refreshCtx)
	refreshCancel()

	if err != nil {
		log.Errorf("Initial stock price refresh failed: %v", err)
	}

	go startPriceScheduler(schedulerCtx)

	log.Info("Hourly stock price scheduler started")

	gin.SetMode(gin.ReleaseMode)

	router := gin.Default()

	if err := router.SetTrustedProxies(nil); err != nil {
		log.Fatal(err)
	}

	router.POST("/reward", createReward)

	router.GET("/today-stocks/:userId", getTodayStocks)

	router.GET("/stats/:userId", getStats)

	router.GET("/portfolio/:userId", getPortfolio)

	router.GET("/historical-inr/:userId", getHistoricalINR)

	log.Info("Starting Stocky server on port 8080")
	err = router.Run(":8080")

	if err != nil {
		log.Fatal(err)
	}
}

func getTodayStocks(c *gin.Context) {

	userID, err := strconv.Atoi(c.Param("userId"))

	if err != nil || userID <= 0 {
		c.JSON(400, gin.H{
			"error": "Invalid user ID",
		})
		return
	}

	location, err := time.LoadLocation("Asia/Kolkata")

	if err != nil {
		log.Errorf("Failed to load timezone: %v", err)
		c.JSON(500, gin.H{
			"error": "Unable to determine date",
		})
		return
	}

	now := time.Now().In(location)

	startOfDay := time.Date(
		now.Year(),
		now.Month(),
		now.Day(),
		0, 0, 0, 0,
		location,
	)

	endOfDay := startOfDay.AddDate(0, 0, 1)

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
		c.JSON(500, gin.H{
			"error": "Unable to verify user",
		})
		return
	}

	if !userExists {
		c.JSON(404, gin.H{
			"error": "User not found",
		})
		return
	}

	rows, err := db.QueryContext(ctx, `
	SELECT
		r.reward_id,
		s.stock_symbol,
		r.stock_quantity,
		r.stock_rewarded_at
	FROM reward_events r
	JOIN stocks s ON r.stock_id = s.stock_id
	WHERE r.user_id = $1
		AND r.stock_rewarded_at >= $2
		AND r.stock_rewarded_at < $3
	ORDER BY r.stock_rewarded_at DESC, r.reward_id DESC
	`, userID, startOfDay, endOfDay)

	if err != nil {
		log.Errorf("Failed to fetch today's rewards: %v", err)
		c.JSON(500, gin.H{
			"error": "Unable to fetch today's rewards",
		})
		return
	}

	defer rows.Close()

	rewards := make([]StockReward, 0)

	for rows.Next() {

		var reward StockReward

		err = rows.Scan(
			&reward.RewardID,
			&reward.StockSymbol,
			&reward.StockQuantity,
			&reward.StockRewardedAt,
		)

		if err != nil {
			log.Errorf("Failed to scan reward: %v", err)
			c.JSON(500, gin.H{
				"error": "Unable to read reward details",
			})
			return
		}
		rewards = append(rewards, reward)
	}

	if err = rows.Err(); err != nil {
		log.Errorf("Failed to iterate reward results: %v", err)
		c.JSON(500, gin.H{
			"error": "Unable to read reward details",
		})
		return
	}

	log.Infof("Fetching stocks details for user %d", userID)

	c.JSON(200, gin.H{
		"user_id": userID,
		"date":    startOfDay.Format("2006-01-02"),
		"rewards": rewards,
	})

}

func createReward(c *gin.Context) {
	var request RewardRequest

	err := c.ShouldBindJSON(&request)

	if err != nil {

		log.Warnf("JSON binding failed: %v", err)

		c.JSON(400, gin.H{
			"error": "Invalid request body",
		})
		return
	}

	if request.UserID <= 0 {

		log.Warn("user ID cannot be zero or negative, Enter valid user ID")

		c.JSON(400, gin.H{
			"error": "Invalid user ID, it must be greater than zero",
		})
		return
	}

	if strings.TrimSpace(request.StockSymbol) == "" {

		log.Warn("Stock Symbol is missing")

		c.JSON(400, gin.H{
			"error": "Stock Symbol is missing",
		})
		return

	}

	if !request.StockQuantity.IsPositive() {

		log.Warn("Stock quantity must be greater than zero")

		c.JSON(400, gin.H{
			"error": "Invalid Stock Quantity, It must be greater than zero",
		})
		return
	}

	if request.StockRewardedAt.IsZero() {

		log.Error("Reward timestamp is missing")

		c.JSON(400, gin.H{
			"error": "Reward timestamp is required",
		})
		return
	}

	request.StockSymbol = strings.ToUpper(strings.TrimSpace(request.StockSymbol))

	if !request.StockQuantity.Equal(request.StockQuantity.Truncate(6)) {
		c.JSON(400, gin.H{
			"error": "Stock quantity cannot exceed six decimal places",
		})
		return
	}

	if request.StockRewardedAt.After(time.Now()) {
		c.JSON(400, gin.H{
			"error": "Reward timestamp cannot be in the future",
		})
		return
	}

	idempotencyKey := strings.TrimSpace(c.GetHeader("Idempotency-Key"))

	if idempotencyKey == "" || len(idempotencyKey) > 255 {
		c.JSON(400, gin.H{
			"error": "Idempotency key must contain 1 to 255 bytes",
		})
		return
	}

	maxQuantity := decimal.RequireFromString("999999999999.999999")

	if request.StockQuantity.GreaterThan(maxQuantity) {
		c.JSON(400, gin.H{
			"error": "Stock quantity exceeds maximum allowed limit",
		})
		return
	}

	if len(request.StockSymbol) > 20 {
		c.JSON(400, gin.H{
			"error": "Stock symbol cannot exceed 20 characters",
		})
		return
	}

	ctx, cancel := context.WithTimeout(
		c.Request.Context(),
		5*time.Second,
	)
	defer cancel()

	tx, err := db.BeginTx(ctx, nil)

	if err != nil {
		log.Errorf("Failed to begin transaction : %v", err)
		c.JSON(503, gin.H{
			"error": "unable to process reward",
		})
		return
	}

	defer tx.Rollback()
	var existingRewardID int64
	var existingUserID int
	var existingStockSymbol string
	var existingQuantity decimal.Decimal
	var existingRewardedAt time.Time

	request.StockRewardedAt = request.StockRewardedAt.Truncate(time.Microsecond)

	err = tx.QueryRowContext(ctx, `
		SELECT r.reward_id,
			r.user_id,
			s.stock_symbol,
			r.stock_quantity,
			r.stock_rewarded_at
		FROM reward_events r
		JOIN stocks s ON r.stock_id = s.stock_id
		WHERE r.idempotency_key = $1
		`, idempotencyKey).Scan(
		&existingRewardID,
		&existingUserID,
		&existingStockSymbol,
		&existingQuantity,
		&existingRewardedAt,
	)

	if err == nil {
		samePayload := existingUserID == request.UserID &&
			existingStockSymbol == request.StockSymbol &&
			existingQuantity.Equal(request.StockQuantity) &&
			existingRewardedAt.Equal(request.StockRewardedAt)

		if samePayload {
			c.JSON(200, gin.H{
				"message":   "Reward already processed",
				"reward_id": existingRewardID,
			})
		} else {
			c.JSON(409, gin.H{
				"error": "Idempotency key already used with a different payload",
			})
		}
		return
	}

	if err != sql.ErrNoRows {
		log.Errorf("Idempotency lookup failed: %v", err)
		c.JSON(500, gin.H{
			"error": "Unable to process reward",
		})
		return
	}

	var userExists bool

	err = tx.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM users WHERE user_id = $1
		)
	`, request.UserID).Scan(&userExists)

	if err != nil {
		log.Errorf("User verification failed: %v", err)
		c.JSON(500, gin.H{
			"error": "Unable to verify user",
		})
		return
	}

	if !userExists {
		c.JSON(404, gin.H{
			"error": "User not found",
		})
		return
	}

	var stockID int64
	var isActive bool

	err = tx.QueryRowContext(ctx, `
		SELECT stock_id, is_active
		FROM stocks
		WHERE stock_symbol = $1
		FOR SHARE
	`, request.StockSymbol).Scan(&stockID, &isActive)

	if err == sql.ErrNoRows {
		c.JSON(404, gin.H{
			"error": "Stock not found",
		})
		return
	}

	if err != nil {
		log.Errorf("Stock verification failed: %v", err)
		c.JSON(500, gin.H{
			"error": "Unable to verify stock",
		})
		return
	}

	if !isActive {
		c.JSON(409, gin.H{
			"error": "Stock is inactive",
		})
		return
	}

	var rewardID int64

	err = tx.QueryRowContext(ctx, `
		INSERT INTO reward_events (
			user_id,
			stock_id,
			stock_quantity,
			stock_rewarded_at,
			idempotency_key
		)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (idempotency_key) DO NOTHING
		RETURNING reward_id
	`,
		request.UserID,
		stockID,
		request.StockQuantity,
		request.StockRewardedAt,
		idempotencyKey,
	).Scan(&rewardID)

	if err == sql.ErrNoRows {

		err = tx.QueryRowContext(ctx, `
			SELECT r.reward_id,
					r.user_id,
					s.stock_symbol,
					r.stock_quantity,
					r.stock_rewarded_at
			FROM reward_events r
			JOIN stocks s ON r.stock_id = s.stock_id
			WHERE r.idempotency_key = $1
		`, idempotencyKey).Scan(
			&existingRewardID,
			&existingUserID,
			&existingStockSymbol,
			&existingQuantity,
			&existingRewardedAt,
		)

		if err != nil {
			log.Errorf("Failed to fetch existing reward: %v", err)
			c.JSON(500, gin.H{
				"error": "Unable to fetch existing reward",
			})
			return
		}

		samePayload := existingUserID == request.UserID &&
			existingStockSymbol == request.StockSymbol &&
			existingQuantity.Equal(request.StockQuantity) &&
			existingRewardedAt.Equal(request.StockRewardedAt)

		if samePayload {
			c.JSON(200, gin.H{
				"message":   "Reward already processed",
				"reward_id": existingRewardID,
			})
		} else {
			c.JSON(409, gin.H{
				"error": "Idempotency key already used with a different payload",
			})
		}

		return
	}

	if err != nil {
		log.Errorf("Reward insertion failed: %v", err)
		c.JSON(500, gin.H{
			"error": "Unable to create reward",
		})
		return
	}

	log.Infof("Reward inserted in transaction: %d", rewardID)

	var purchasePrice decimal.Decimal
	var priceRecordedAt time.Time

	err = tx.QueryRowContext(ctx, `
		SELECT price_inr, recorded_at
		FROM stock_prices
		WHERE stock_id = $1
		AND recorded_at <= NOW()
		ORDER BY recorded_at DESC
		LIMIT 1
	`, stockID).Scan(&purchasePrice, &priceRecordedAt)

	if err == sql.ErrNoRows {
		c.JSON(503, gin.H{
			"error": "Stock price unavailable",
		})
		return
	}

	if err != nil {
		log.Errorf("Failed to retrieve stock price: %v", err)
		c.JSON(500, gin.H{
			"error": "Unable to retrieve stock price",
		})
		return
	}

	if !purchasePrice.IsPositive() {
		c.JSON(503, gin.H{
			"error": "Invalid stock price",
		})
		return
	}

	if time.Since(priceRecordedAt) > 2*time.Hour {
		c.JSON(503, gin.H{
			"error": "Stock price is stale",
		})
		return
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO user_holdings (
			user_id,
			stock_id,
			total_quantity
		)
		VALUES ($1, $2, $3)
		ON CONFLICT (user_id, stock_id)
		DO UPDATE SET
		total_quantity = user_holdings.total_quantity
					+ EXCLUDED.total_quantity,
		updated_at = NOW()
	`,
		request.UserID,
		stockID,
		request.StockQuantity,
	)

	if err != nil {
		log.Errorf("Failed to update user holdings: %v", err)
		c.JSON(500, gin.H{
			"error": "Unable to update user holdings",
		})
		return
	}

	log.Infof("User holdings updated for user %d", request.UserID)

	err = recordRewardLedger(
		ctx,
		tx,
		rewardID,
		request.UserID,
		stockID,
		request.StockQuantity,
		purchasePrice,
	)

	if err != nil {
		log.Errorf("Failed to record reward ledger: %v", err)
		c.JSON(500, gin.H{
			"error": "Unable to record reward ledger",
		})
		return
	}

	err = tx.Commit()

	if err != nil {
		log.Errorf("Failed to commit reward transaction: %v", err)
		c.JSON(500, gin.H{
			"error": "Unable to commit reward transaction",
		})
		return
	}

	log.Infof("Reward created successfully: %d", rewardID)

	c.JSON(201, gin.H{
		"message":   "Reward created successfully",
		"reward_id": rewardID,
		"data":      request,
	})

}

func getStats(c *gin.Context) {

	userID, err := strconv.Atoi(c.Param("userId"))

	if err != nil || userID <= 0 {
		c.JSON(400, gin.H{
			"error": "Invalid user ID",
		})
		return
	}

	location, err := time.LoadLocation("Asia/Kolkata")

	if err != nil {
		log.Errorf("Failed to load timezone: %v", err)
		c.JSON(500, gin.H{
			"error": "Unable to determine date",
		})
		return
	}

	now := time.Now().In(location)

	startOfDay := time.Date(
		now.Year(),
		now.Month(),
		now.Day(),
		0, 0, 0, 0,
		location,
	)

	endOfDay := startOfDay.AddDate(0, 0, 1)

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
		c.JSON(500, gin.H{
			"error": "Unable to verify user",
		})
		return
	}

	if !userExists {
		c.JSON(404, gin.H{
			"error": "User not found",
		})
		return
	}

	rows, err := db.QueryContext(ctx, `
		SELECT
			s.stock_symbol,
			SUM(r.stock_quantity) AS total_quantity
		FROM reward_events r
		JOIN stocks s ON r.stock_id = s.stock_id
		WHERE r.user_id = $1
			AND r.stock_rewarded_at >= $2
			AND r.stock_rewarded_at < $3
		GROUP BY s.stock_symbol
		ORDER BY s.stock_symbol
	`, userID, startOfDay, endOfDay)

	if err != nil {
		log.Errorf("Failed to fetch today's stock summary: %v", err)
		c.JSON(500, gin.H{
			"error": "Unable to fetch stock summary",
		})
		return
	}

	defer rows.Close()

	todayRewards := make([]StockSummary, 0)

	for rows.Next() {

		var stock StockSummary

		err = rows.Scan(
			&stock.StockSymbol,
			&stock.TotalQuantity,
		)

		if err != nil {
			log.Errorf("Failed to scan reward: %v", err)
			c.JSON(500, gin.H{
				"error": "Unable to read reward details",
			})
			return
		}
		todayRewards = append(todayRewards, stock)
	}
	if err = rows.Err(); err != nil {
		log.Errorf("Failed to iterate stock summary: %v", err)
		c.JSON(500, gin.H{
			"error": "Unable to read stock summary",
		})
		return
	}

	portfolio, err := calculatePortfolio(ctx, userID)

	if err != nil {
		log.Errorf("Portfolio valuation failed: %v", err)
		c.JSON(500, gin.H{
			"error": "Unable to calculate portfolio value",
		})
		return
	}

	c.JSON(200, gin.H{
		"user_id":             userID,
		"date":                startOfDay.Format("2006-01-02"),
		"today_rewards":       todayRewards,
		"portfolio_value_inr": portfolio.TotalValueINR,
		"is_price_stale":      portfolio.IsStale,
	})
}

func getPortfolio(c *gin.Context) {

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

	portfolio, err := calculatePortfolio(ctx, userID)

	if err != nil {
		log.Errorf("Portfolio valuation failed: %v", err)
		c.JSON(500, gin.H{
			"error": "Unable to calculate portfolio value",
		})
		return
	}

	c.JSON(200, gin.H{
		"user_id":         userID,
		"holdings":        portfolio.Holdings,
		"total_value_inr": portfolio.TotalValueINR,
		"is_stale":        portfolio.IsStale,
	})
}
