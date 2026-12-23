INSERT INTO link_metadata(network_code,domain,is_manual,updated_by)
SELECT DISTINCT g.network_code,g.domain,1,'catalog-reconciliation'
FROM gam_ad_unit_creations g
JOIN soap_accounts a ON a.id=g.gam_account_id AND a.network_code=g.network_code
WHERE g.status='created'
  AND g.provider_id LIKE CONCAT('networks/',g.network_code,'/adUnits/%')
  AND RIGHT(g.domain,1+CHAR_LENGTH(TRIM(TRAILING '/' FROM SUBSTRING_INDEX(g.site_url,'://',-1)))) =
      CONCAT('.',TRIM(TRAILING '/' FROM SUBSTRING_INDEX(g.site_url,'://',-1)))
ON DUPLICATE KEY UPDATE is_manual=1;
