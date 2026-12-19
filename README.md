## Overview

Stocky is a backend application built using Go, Gin and PostgreSQL to manage fractional stock rewards.

Users can receive stock rewards, view their stock holdings and check current and historical portfolio values in INR.

The application also uses a double-entry ledger to track stock transactions and additional charges paid by the company. Stock prices are simulated and updated every hour.

## Tech Stack

- Go (Golang)
- Gin Framework
- PostgreSQL
- Logrus
- Shopspring Decimal
- Postman (API testing)

## Project Structure

| File | Description |
|---|---|
| main.go | Defines API routes and handles stock reward requests. |
| database.go | Handles database connection. |
| ledger.go | Records stock transactions and company expenses. |
| portfolio.go | Calculates current stock holdings and portfolio value. |
| historical.go | Calculates historical portfolio values. |
| prices.go | Generates and updates stock prices every hour. |
| migrations/ | Contains database schema and initial data. |

## REST APIs

| Method | Endpoint | Description |
|---|---|---|
| POST | /reward | Adds a stock reward for a user. |
| GET | /today-stocks/{userId} | Returns today's stock rewards. |
| GET | /historical-inr/{userId} | Returns historical portfolio values until yesterday. |
| GET | /stats/{userId} | Returns today's reward summary and current portfolio value. |
| GET | /portfolio/{userId} | Returns stock holdings and their current INR values. |

## Implementation Details

- Used PostgreSQL transactions to ensure reward records, holdings and ledger entries are updated together.
- Used idempotency keys and unique constraints to avoid duplicate rewards.
- Used Shopspring Decimal instead of floating point numbers to avoid precision issues.
- Maintained separate ledgers for stock quantities and INR transactions.
- Used a background goroutine to update stock prices every hour.
- Stored previous stock prices to calculate historical portfolio values.
- Used Asia/Kolkata timezone for date-based calculations.
- Used Logrus for logging and error tracking.
- Used database indexing, connection pooling and aggregated holdings to improve performance.

## Edge Cases Handled

- Duplicate and concurrent reward requests.
- Invalid user IDs, stock symbols and stock quantities.
- Inactive stocks.
- Missing or stale stock prices.
- Database transaction failures and rollback.
- Decimal precision and rounding.

## Setup and Execution

1. Install Go and PostgreSQL.
2. Create a PostgreSQL database named `assignment`.
3. Configure database credentials in the `.env` file using `.env.example` as a reference.
4. Execute the SQL migration files in order.
5. Make sure initial stock prices are available in the database.

The application runs at `http://localhost:8080`.

The APIs can be tested using Postman.
