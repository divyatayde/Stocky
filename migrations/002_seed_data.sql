INSERT INTO users (user_name)
VALUES
    ('Test User 1'),
    ('Test User 2'),
    ('Test User 3');

INSERT INTO stocks (stock_symbol, company_name)
VALUES
    ('RELIANCE', 'Reliance Industries Limited'),
    ('TCS', 'Tata Consultancy Services Limited'),
    ('INFOSYS', 'Infosys Limited');


INSERT INTO ledger_accounts (account_name, account_type)
VALUES
    ('CASH', 'ASSET'),
    ('STOCK_INVENTORY', 'ASSET'),
    ('REWARD_EXPENSE', 'EXPENSE'),
    ('BROKERAGE_EXPENSE', 'EXPENSE'),
    ('STT_EXPENSE', 'EXPENSE'),
    ('GST_EXPENSE', 'EXPENSE'),
    ('REGULATORY_EXPENSE', 'EXPENSE');

INSERT INTO stock_accounts (account_type)
VALUES
    ('COMPANY_INVENTORY'),
    ('EXTERNAL_CLEARING');

INSERT INTO stock_accounts (account_type, user_id)
SELECT 'USER_HOLDINGS', user_id
FROM users;

