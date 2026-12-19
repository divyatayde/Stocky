INSERT INTO stock_prices (stock_id, price_inr)
SELECT stock_id, 1500.0000
FROM stocks
WHERE stock_symbol = 'RELIANCE';

INSERT INTO stock_prices (stock_id, price_inr)
SELECT stock_id, 3500.0000
FROM stocks
WHERE stock_symbol = 'TCS';

INSERT INTO stock_prices (stock_id, price_inr)
SELECT stock_id, 1600.0000
FROM stocks
WHERE stock_symbol = 'INFOSYS';