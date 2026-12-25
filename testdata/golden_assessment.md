# Risk assessment report

- Transaction: txn-0002
- Score: 100 / 100
- Band: critical
- Model version: risk-model-1.0.0
- Policy version: risk-policy-1.0.0
- Review required: yes

## Band thresholds

| Band | Score range |
| --- | --- |
| low | 0.00 - 24.99 |
| medium | 25.00 - 49.99 |
| high | 50.00 - 74.99 |
| critical | 75.00 - 100.00 |

## Signals (18)

| Signal | Code | Feature | Value | Weight | Contribution | Method |
| --- | --- | --- | --- | --- | --- | --- |
| rule.amount_ratio_10x | amount_far_above_baseline | amount_vs_avg_30d | 12.5 | 35 | 35 | rule |
| rule.cvv_mismatch | cvv_mismatch | cvv_mismatch | 1 | 25 | 25 | rule |
| rule.amount_ratio_3x | amount_above_baseline | amount_vs_avg_30d | 12.5 | 20 | 20 | rule |
| rule.avs_mismatch | address_mismatch | avs_mismatch | 1 | 20 | 20 | rule |
| rule.chargeback_history | prior_chargeback | chargeback_count_180d | 1 | 20 | 20 | rule |
| rule.geo_spread_3 | geo_spread | distinct_countries_24h | 4 | 20 | 20 | rule |
| rule.device_spread_4 | device_spread | distinct_devices_7d | 5 | 15 | 15 | rule |
| rule.failed_auth_5 | failed_auth_burst | failed_auth_attempts_24h | 6 | 15 | 15 | rule |
| rule.ip_risk_70 | risky_ip | ip_risk_score | 85 | 15 | 15 | rule |
| rule.velocity_1h_5 | velocity_spike_1h | tx_count_1h | 7 | 15 | 15 | rule |
| rule.velocity_24h_20 | velocity_spike_24h | tx_count_24h | 28 | 15 | 15 | rule |
| rule.account_age_7 | new_account | account_age_days | 3 | 10 | 10 | rule |
| rule.card_age_3 | new_card | card_age_days | 2 | 10 | 10 | rule |
| rule.foreign_country | foreign_country | is_foreign_country | 1 | 10 | 10 | rule |
| rule.merchant_category_high | risky_merchant_category | merchant_category_risk | 0.8 | 10 | 10 | rule |
| rule.new_device | new_device | is_new_device | 1 | 10 | 10 | rule |
| rule.rapid_repeat | rapid_repeat | minutes_since_last_tx | 1 | 10 | 10 | rule |
| rule.night_transaction | night_transaction | is_night | 1 | 5 | 5 | rule |

## Missing features

- none

## Warnings

- none

## Next checks

1. `verify_amount_with_cardholder` Confirm the transaction amount matches the cardholder intent. (signal rule.amount_ratio_10x, feature amount_vs_avg_30d)
2. `verify_billing_details` Re-check the billing address and cardholder details. (signal rule.cvv_mismatch, feature cvv_mismatch)
3. `verify_amount_with_cardholder` Confirm the transaction amount matches the cardholder intent. (signal rule.amount_ratio_3x, feature amount_vs_avg_30d)
4. `verify_billing_details` Re-check the billing address and cardholder details. (signal rule.avs_mismatch, feature avs_mismatch)
5. `review_dispute_history` Review the dispute history of the account and instrument. (signal rule.chargeback_history, feature chargeback_count_180d)
6. `verify_geolocation` Verify the countries and IP addresses tied to the recent sessions. (signal rule.geo_spread_3, feature distinct_countries_24h)
7. `verify_devices` Confirm the devices registered on the account in the last 7 days. (signal rule.device_spread_4, feature distinct_devices_7d)
8. `review_authentication_log` Review the authentication attempts and lockout state of the account. (signal rule.failed_auth_5, feature failed_auth_attempts_24h)
9. `verify_geolocation` Verify the countries and IP addresses tied to the recent sessions. (signal rule.ip_risk_70, feature ip_risk_score)
10. `review_recent_transactions` List the transactions from the last hour and confirm the cardholder initiated them. (signal rule.velocity_1h_5, feature tx_count_1h)
11. `review_recent_transactions` List the transactions from the last hour and confirm the cardholder initiated them. (signal rule.velocity_24h_20, feature tx_count_24h)
12. `confirm_account_ownership` Confirm account ownership with an independent contact channel. (signal rule.account_age_7, feature account_age_days)
13. `verify_instrument` Verify the payment instrument with the issuing bank or cardholder. (signal rule.card_age_3, feature card_age_days)
14. `verify_geolocation` Verify the countries and IP addresses tied to the recent sessions. (signal rule.foreign_country, feature is_foreign_country)
15. `verify_merchant` Verify the merchant and its category reputation. (signal rule.merchant_category_high, feature merchant_category_risk)
16. `verify_devices` Confirm the devices registered on the account in the last 7 days. (signal rule.new_device, feature is_new_device)
17. `review_recent_transactions` List the transactions from the last hour and confirm the cardholder initiated them. (signal rule.rapid_repeat, feature minutes_since_last_tx)
18. `confirm_with_cardholder` Contact the cardholder to confirm the transaction and its time. (signal rule.night_transaction, feature is_night)
19. `escalate_to_reviewer` Route this assessment to a human reviewer before any case action.
20. `hold_until_review` Hold this transaction until a human reviewer records an outcome.

## Explanation

Transaction txn-0002 is in band critical.

### Signal explanations

- `rule.amount_ratio_10x`: Feature amount_vs_avg_30d fired amount_far_above_baseline.
- `rule.cvv_mismatch`: Feature cvv_mismatch fired cvv_mismatch.
- `rule.amount_ratio_3x`: Feature amount_vs_avg_30d fired amount_above_baseline.
- `rule.avs_mismatch`: Feature avs_mismatch fired address_mismatch.
- `rule.chargeback_history`: Feature chargeback_count_180d fired prior_chargeback.
- `rule.geo_spread_3`: Feature distinct_countries_24h fired geo_spread.
- `rule.device_spread_4`: Feature distinct_devices_7d fired device_spread.
- `rule.failed_auth_5`: Feature failed_auth_attempts_24h fired failed_auth_burst.
- `rule.ip_risk_70`: Feature ip_risk_score fired risky_ip.
- `rule.velocity_1h_5`: Feature tx_count_1h fired velocity_spike_1h.
- `rule.velocity_24h_20`: Feature tx_count_24h fired velocity_spike_24h.
- `rule.account_age_7`: Feature account_age_days fired new_account.
- `rule.card_age_3`: Feature card_age_days fired new_card.
- `rule.foreign_country`: Feature is_foreign_country fired foreign_country.
- `rule.merchant_category_high`: Feature merchant_category_risk fired risky_merchant_category.
- `rule.new_device`: Feature is_new_device fired new_device.
- `rule.rapid_repeat`: Feature minutes_since_last_tx fired rapid_repeat.
- `rule.night_transaction`: Feature is_night fired night_transaction.

### Uncertainty

No baseline was supplied, so no statistical anomaly was evaluated.

### Proposed checks

- Call the cardholder on a verified number.

## Review gate

This report never approves, blocks or executes anything. A human reviewer must record an outcome before any case action is executed.
