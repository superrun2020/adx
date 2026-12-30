package main

import (
	"context"
	"database/sql"
	"net/http"
	"strconv"
	"strings"
)

// Resolve ownership once per registered link, then use indexed event lookups.
func (a *app) channelAssignedScope(ctx context.Context, channelID int64, accountExpr, domainExpr, eventDate string) (string, []any, error) {
	today := dbSQL("date('now','+8 hours')", "DATE(UTC_TIMESTAMP()+INTERVAL 8 HOUR)")
	query := "WITH inventory AS (" +
		"SELECT m.domain,s.id account_id,s.network_code,m.channel_start_date starts FROM link_metadata m JOIN soap_accounts s ON s.network_code=m.network_code WHERE s.status='active' " +
		"UNION SELECT d.domain,s.id,s.network_code,NULL FROM channel_domains d JOIN soap_accounts s ON (d.gam_account_id IS NULL OR d.gam_account_id=s.id) WHERE s.status='active' " +
		"AND NOT EXISTS (SELECT 1 FROM link_metadata m WHERE m.network_code=s.network_code AND m.domain=d.domain)) " +
		"SELECT DISTINCT i.domain,i.account_id,i.starts FROM inventory i WHERE " +
		channelDomainOwnerAtSQL("i.domain", today, "i.network_code") + "=? ORDER BY i.account_id,i.starts,i.domain"
	rows, err := a.db.QueryContext(ctx, query, channelID)
	if err != nil {
		return "", nil, err
	}
	defer rows.Close()
	type scopeKey struct {
		account int64
		start   string
	}
	domains := map[scopeKey][]string{}
	keys := []scopeKey{}
	for rows.Next() {
		var domain string
		var account int64
		var start sql.NullString
		if err := rows.Scan(&domain, &account, &start); err != nil {
			return "", nil, err
		}
		if !isInventorySubdomain(domain) {
			continue
		}
		key := scopeKey{account, start.String}
		if _, ok := domains[key]; !ok {
			keys = append(keys, key)
		}
		domains[key] = append(domains[key], domain)
	}
	if err := rows.Err(); err != nil {
		return "", nil, err
	}
	clauses, args := []string{}, []any{}
	for _, key := range keys {
		names := domains[key]
		clause := "(" + accountExpr + "=? AND " + domainExpr + " IN (" + strings.TrimSuffix(strings.Repeat("?,", len(names)), ",") + ")"
		args = append(args, key.account)
		for _, name := range names {
			args = append(args, name)
		}
		if key.start != "" {
			clause += " AND " + eventDate + ">=?"
			args = append(args, key.start)
		}
		clauses = append(clauses, clause+")")
	}
	if len(clauses) == 0 {
		return "1=0", nil, nil
	}
	return "(" + strings.Join(clauses, " OR ") + ")", args, nil
}

func channelDomainOwnerAtSQL(domainExpr, dateExpr, networkExpr string) string {
	domain := "LOWER(RTRIM(SUBSTR(" + domainExpr + ",1,INSTR(" + domainExpr + "||'/', '/')-1),'.'))"
	if mysqlBackend {
		domain = "LOWER(TRIM(TRAILING '.' FROM SUBSTRING_INDEX(" + domainExpr + ",'/',1)))"
	}
	return "(SELECT CASE WHEN owner.starts>" + dateExpr + " THEN 0 ELSE owner.channel_id END FROM (" +
		"SELECT COALESCE(m.channel_id,0) channel_id,m.domain,3 priority,m.updated_at stamp,m.network_code network,m.channel_assigned explicit,m.channel_start_date starts FROM link_metadata m WHERE m.channel_assigned=1 OR m.channel_id IS NOT NULL " +
		"UNION ALL SELECT d.channel_id,d.root_domain,2 priority,d.effective_from stamp,NULL network,0 explicit,NULL starts FROM gam_domain_channel_assignments d WHERE d.effective_from<=" + dateExpr + " " +
		"UNION ALL SELECT cd.channel_id,cd.domain,1 priority,cd.created_at stamp,s.network_code network,0 explicit,NULL starts FROM channel_domains cd LEFT JOIN soap_accounts s ON s.id=cd.gam_account_id" +
		") owner WHERE (owner.network IS NULL OR owner.network=" + networkExpr + ") AND (" + domain + "=LOWER(owner.domain) OR (owner.explicit=0 AND " + domain + " LIKE " + dbSQL("'%.'||LOWER(owner.domain)", "CONCAT('%.',LOWER(owner.domain))") + ")) " +
		"ORDER BY LENGTH(owner.domain) DESC,owner.priority DESC,owner.stamp DESC LIMIT 1)"
}

func factNetworkSQL(alias string) string {
	source := alias + ".source_file"
	if mysqlBackend {
		return "CASE WHEN " + source + " LIKE 'gam-rest:%' THEN SUBSTRING_INDEX(SUBSTR(" + source + ",10),':',1) ELSE '' END"
	}
	return "CASE WHEN " + source + " LIKE 'gam-rest:%' THEN substr(" + source + ",10,instr(substr(" + source + ",10)||':',':')-1) ELSE '' END"
}

func dashboardDomainScopeSQL(alias string, channelID int64) string {
	s := channelDomainScopeSQL(alias, channelID)
	if !mysqlBackend {
		return s
	}
	return strings.NewReplacer(mappedDomainSQL(alias), alias+".scope_site", factNetworkSQL(alias), alias+".scope_network").Replace(s)
}
func channelDomainScopeSQL(alias string, channelID int64) string {
	domain, network := mappedDomainSQL(alias), factNetworkSQL(alias)
	owner := channelDomainOwnerAtSQL(domain, alias+".report_date", network)
	if mysqlBackend {
		// An exact explicit assignment wins over every parent, legacy link
		// and dated root. Resolve it on the unique (network,domain) key.
		// Explicitly unassigned and not-yet-effective links must return 0.
		exact := "(SELECT CASE WHEN x.channel_start_date>" + alias + ".report_date THEN 0 ELSE COALESCE(x.channel_id,0) END FROM link_metadata x WHERE x.network_code=" + network + " AND x.domain=LOWER(TRIM(TRAILING '.' FROM SUBSTRING_INDEX(" + domain + ",'/',1))) COLLATE utf8mb4_0900_as_ci AND x.channel_assigned=1 LIMIT 1)"
		owner = exact + "," + owner
	}
	return "COALESCE(" + owner + "," + alias + ".channel_id)=" + strconv.FormatInt(channelID, 10)
}

func channelRuleShareForSQL(alias string, channelID int64) string {
	return channelRuleShareAtSQL(alias, strconv.FormatInt(channelID, 10))
}

func channelRuleShareAtSQL(alias, id string) string {
	return channelRuleShareForDomainSQL(alias, id, mappedDomainSQL(alias))
}
func channelRuleShareForDomainSQL(alias, id, domain string) string {
	return channelRuleShareWithFallbackSQL(alias, id, domain, configuredChannelShareSQL(id))
}

// A missing version must never silently turn a partial share into 100%.
func configuredChannelShareSQL(id string) string {
	return "COALESCE((SELECT ch.share_percent FROM channels ch WHERE ch.id=" + id + " AND ch.status NOT IN ('sync_only','deleted') AND ch.internal_only=0),0)"
}
func channelRuleShareWithFallbackSQL(alias, id, domain, fallback string) string {
	return "COALESCE(" +
		"(SELECT r.share_percent FROM channel_domain_share_rules r JOIN upstream_accounts u ON u.id=r.upstream_account_id " +
		"WHERE r.channel_id=" + id + " AND u.account_key=" + alias + ".account" + noCaseSQL + " " +
		"AND (r.domain='' OR r.domain=" + domain + noCaseSQL + ") AND r.effective_from<=" + alias + ".report_date " +
		"ORDER BY CASE WHEN r.domain='' THEN 1 ELSE 0 END,r.effective_from DESC,r.id DESC LIMIT 1)," +
		"(SELECT r.share_percent FROM channel_share_rules r WHERE r.channel_id=" + id + " AND r.scope_type='ad_unit' " +
		"AND r.scope_value=" + alias + ".ad_unit" + noCaseSQL + " AND r.effective_from<=" + alias + ".report_date ORDER BY r.effective_from DESC,r.id DESC LIMIT 1)," +
		"(SELECT r.share_percent FROM channel_share_rules r WHERE r.channel_id=" + id + " AND r.scope_type='account' " +
		"AND r.scope_value=" + alias + ".account" + noCaseSQL + " AND r.effective_from<=" + alias + ".report_date ORDER BY r.effective_from DESC,r.id DESC LIMIT 1)," +
		"(SELECT v.share_percent FROM channel_share_versions v WHERE v.channel_id=" + id + " AND v.effective_from<=" + alias + ".report_date ORDER BY v.effective_from DESC,v.id DESC LIMIT 1)," + fallback + ")"
}

func settledRevenueForChannelSQL(alias string, channelID int64) string {
	return "(" + alias + ".revenue*(" + upstreamShareSQL(alias) + "/100.0)*(" + channelRuleShareForSQL(alias, channelID) + "/100.0))"
}

func assignedSitesSQL() string {
	return "WITH assigned AS (" +
		"SELECT m.domain,m.channel_id,m.network_code,s.id gam_account_id,m.updated_at assigned_at,m.adx_txt link_txt " +
		"FROM link_metadata m LEFT JOIN soap_accounts s ON s.network_code=m.network_code " +
		"UNION ALL SELECT d.domain,d.channel_id,COALESCE(s.network_code,''),d.gam_account_id,d.created_at,'' " +
		"FROM channel_domains d LEFT JOIN soap_accounts s ON s.id=d.gam_account_id " +
		"WHERE NOT EXISTS (SELECT 1 FROM link_metadata m WHERE lower(m.domain)=lower(d.domain) AND m.channel_id=d.channel_id)) " +
		"SELECT DISTINCT a.channel_id channelId,a.domain,COALESCE(NULLIF(a.link_txt,''),cd.adx_txt,'') adxTxt,a.gam_account_id gamAccountId," +
		"COALESCE(s.name,'') accountName,a.network_code networkCode,a.assigned_at assignedAt " +
		"FROM assigned a LEFT JOIN channel_domains cd ON lower(cd.domain)=lower(a.domain) AND cd.channel_id=a.channel_id AND (cd.gam_account_id IS NULL OR cd.gam_account_id=a.gam_account_id) " +
		"LEFT JOIN soap_accounts s ON s.id=a.gam_account_id WHERE a.channel_id IS NOT NULL AND " +
		channelDomainOwnerAtSQL("a.domain", dbSQL("date('now','+8 hours')", "DATE(UTC_TIMESTAMP()+INTERVAL 8 HOUR)"), "a.network_code") + "=a.channel_id"
}

func (a *app) channelDomains(w http.ResponseWriter, r *http.Request) {
	channelID := currentUser(r).ChannelID.Int64
	// Keep GAM identifiers and ads.txt in the operations catalog only.
	sql := "SELECT domain,assignedAt FROM (" + assignedSitesSQL() + ") sites WHERE channelId=? ORDER BY domain,assignedAt"
	rows, err := queryMaps(a.db, sql, channelID)
	if err != nil {
		writeError(w, 500, "channel_domains_unavailable")
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "items": rows})
}

func (a *app) channelContract(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	registration, found := a.one("SELECT id,company_name companyName,contact_name contactName,registration_number registrationNumber,country,registered_address registeredAddress,phone,status,created_at createdAt FROM channel_registrations WHERE user_id=?", user.ID)
	if !found {
		writeJSON(w, 200, map[string]any{"ok": true, "contract": map[string]any{"status": "registered", "registration": map[string]any{
			"companyName": user.CompanyName, "contactName": user.Name, "email": user.Email,
		}, "assignedDomainCount": 0, "gamAccountCount": 0, "emailVerificationRequired": contractEmailRequired()}})
		return
	}
	var assignedDomainCount, gamAccountCount int
	if user.ChannelID.Valid {
		_ = a.db.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM ("+assignedSitesSQL()+") sites WHERE channelId=?", user.ChannelID.Int64).Scan(&assignedDomainCount)
		_ = a.db.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM soap_accounts WHERE rest_channel_id=?", user.ChannelID.Int64).Scan(&gamAccountCount)
	}
	contract, found := a.one("SELECT version,contract_text contractText,contract_hash contractHash,signer_name signerName,signer_title signerTitle,signed_at signedAt,signature_data signatureData,counter_signer counterSigner,counter_signer_title counterSignerTitle,counter_signature_data counterSignatureData,countersigned_at countersignedAt,signed_pdf_sha256 signedPdfSha256 FROM channel_registration_contracts WHERE registration_id=? ORDER BY id DESC LIMIT 1", intMap(registration, "id"))
	delivery, _ := a.one("SELECT status,attempts,sent_at sentAt FROM channel_contract_mail_deliveries WHERE registration_id=? AND purpose='channel'", intMap(registration, "id"))
	if !found {
		writeJSON(w, 200, map[string]any{"ok": true, "contract": map[string]any{"status": registration["status"], "registration": registration, "assignedDomainCount": assignedDomainCount, "gamAccountCount": gamAccountCount, "emailVerificationRequired": contractEmailRequired(), "emailDelivery": delivery}})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "contract": map[string]any{"status": registration["status"], "registration": registration, "agreement": contract, "assignedDomainCount": assignedDomainCount, "gamAccountCount": gamAccountCount, "emailVerificationRequired": contractEmailRequired(), "emailDelivery": delivery}})
}

func (a *app) channelRegressionEvents(w http.ResponseWriter, r *http.Request) {
	id := currentUser(r).ChannelID
	if !id.Valid || id.Int64 <= 0 {
		writeError(w, 403, "channel_required")
		return
	}
	a.listRegressionEvents(w, r, id.Int64)
}

func (a *app) channelCoverageEvents(w http.ResponseWriter, r *http.Request) {
	a.listCoverageEvents(w, r, currentUser(r).ChannelID.Int64)
}
