UPDATE adx_channel_monthly_bills AS channel_bill
JOIN (
    SELECT links.channel_id, bills.bill_month,
           MIN(CAST(bills.fx_rate AS DECIMAL(32,12))) AS fx_rate
    FROM adx_monthly_bill_links AS links
    JOIN adx_monthly_bills AS bills ON bills.id=links.bill_id
    GROUP BY links.channel_id,bills.bill_month
    HAVING COUNT(DISTINCT bills.currency)=1
       AND MIN(bills.currency)='IDR'
       AND COUNT(DISTINCT CAST(bills.fx_rate AS DECIMAL(32,12)))=1
       AND MIN(CAST(bills.fx_rate AS DECIMAL(32,12)))>0
) AS fx ON fx.channel_id=channel_bill.channel_id AND fx.bill_month=channel_bill.bill_month
SET channel_bill.payout_usd=ROUND(
    CAST(channel_bill.payout_amount AS DECIMAL(32,12))/fx.fx_rate,2
)
WHERE channel_bill.payout_usd IS NULL AND channel_bill.payout_currency='IDR';

UPDATE adx_channel_monthly_bills
SET payout_usd=ROUND(CAST(payout_amount AS DECIMAL(32,12)),2)
WHERE payout_usd IS NULL AND payout_currency='USD';
