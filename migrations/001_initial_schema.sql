CREATE TABLE users (
    user_id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_name VARCHAR(255) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE stocks (
    stock_id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    stock_symbol VARCHAR(20) NOT NULL UNIQUE,
    company_name VARCHAR(150) NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT TRUE
);

CREATE TABLE reward_events (
    reward_id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(user_id),
    stock_id BIGINT NOT NULL REFERENCES stocks(stock_id),
    stock_quantity NUMERIC(18,6) NOT NULL CHECK (stock_quantity > 0),
    stock_rewarded_at TIMESTAMPTZ NOT NULL,
    idempotency_key VARCHAR(255) NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE stock_prices (
    price_id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    stock_id BIGINT NOT NULL REFERENCES stocks(stock_id),
    price_inr NUMERIC(18,4) NOT NULL CHECK (price_inr > 0),
    recorded_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (stock_id, recorded_at)
);

CREATE TABLE user_holdings (
    user_id BIGINT NOT NULL REFERENCES users(user_id),
    stock_id BIGINT NOT NULL REFERENCES stocks(stock_id),
    total_quantity NUMERIC(18,6) NOT NULL DEFAULT 0 CHECK (total_quantity >= 0),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, stock_id)
);

CREATE TABLE ledger_accounts (
    account_id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    account_name VARCHAR(255) NOT NULL UNIQUE,
    account_type VARCHAR(20) NOT NULL CHECK (account_type IN ('ASSET', 'EXPENSE', 'LIABILITY', 'REVENUE', 'EQUITY'))
);

CREATE TABLE ledger_transactions (
    transaction_id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    reward_id BIGINT REFERENCES reward_events(reward_id),
    transaction_type VARCHAR(30) NOT NULL 
        CHECK (transaction_type IN(
            'STOCK_PURCHASE',
            'STOCK_REWARD',
            'ADJUSTMENT',
            'REFUND',
            'STOCK_SPLIT',
            'STOCK_MERGER'
        )),
    original_transaction_id BIGINT REFERENCES ledger_transactions(transaction_id),
    description TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
 
CREATE TABLE ledger_entries (
    entry_id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    transaction_id BIGINT NOT NULL REFERENCES ledger_transactions(transaction_id),
    account_id BIGINT NOT NULL REFERENCES ledger_accounts(account_id),
    entry_type VARCHAR(10) NOT NULL CHECK (entry_type IN ('DEBIT', 'CREDIT')),
    amount NUMERIC(18,4) NOT NULL CHECK (amount > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE stock_accounts (
    stock_account_id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    account_type VARCHAR(30) NOT NULL
        CHECK (account_type IN (
            'COMPANY_INVENTORY',
            'EXTERNAL_CLEARING',
            'USER_HOLDINGS'
        )),
    user_id BIGINT REFERENCES users(user_id),
    CHECK (
        (account_type = 'USER_HOLDINGS' AND user_id IS NOT NULL)
        OR
        (account_type IN ('COMPANY_INVENTORY', 'EXTERNAL_CLEARING') AND user_id IS NULL)
    )
);

CREATE UNIQUE INDEX uq_stock_account_user
ON stock_accounts (user_id)
WHERE account_type = 'USER_HOLDINGS';

CREATE UNIQUE INDEX uq_stock_account_company
ON stock_accounts (account_type)
WHERE user_id IS NULL;

CREATE TABLE stock_ledger_entries (
    entry_id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    transaction_id BIGINT NOT NULL REFERENCES ledger_transactions(transaction_id),
    stock_account_id BIGINT NOT NULL REFERENCES stock_accounts(stock_account_id),
    stock_id BIGINT NOT NULL REFERENCES stocks(stock_id),
    entry_type VARCHAR(10) NOT NULL CHECK (entry_type IN ('DEBIT', 'CREDIT')),
    quantity NUMERIC(18,6) NOT NULL CHECK (quantity > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_reward_events_user_date
ON reward_events (user_id, stock_rewarded_at);

CREATE INDEX idx_reward_events_stock
ON reward_events (stock_id);

CREATE INDEX idx_ledger_transactions_reward
ON ledger_transactions (reward_id);

CREATE INDEX idx_ledger_entries_transaction
ON ledger_entries (transaction_id);

CREATE INDEX idx_ledger_entries_account
ON ledger_entries (account_id);

CREATE INDEX idx_stock_ledger_entries_transaction
ON stock_ledger_entries (transaction_id);

CREATE INDEX idx_stock_ledger_entries_account_stock
ON stock_ledger_entries (stock_account_id, stock_id);