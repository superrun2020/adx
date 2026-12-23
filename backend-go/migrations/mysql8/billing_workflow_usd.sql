ALTER TABLE adx_channel_monthly_bills
    ADD COLUMN payout_usd VARCHAR(64) DEFAULT NULL AFTER payout_amount;
