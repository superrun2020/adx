package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

func (a *app) listLinkMetadata(w http.ResponseWriter, r *http.Request) error {
	fields := "m.network_code networkCode,m.domain,m.is_manual isManual,m.channel_id channelId,m.channel_assigned channelAssigned,m.adx_txt adxTxt"
	if currentUser(r).canView("links") {
		fields += ",s.account_email accountEmail,s.name gamAccountName,m.monitor_domains_json monitorDomainsJson,COALESCE(c.name,'') channelName,m.notes"
	}
	items, err := queryMaps(a.db, "SELECT "+fields+" FROM link_metadata m LEFT JOIN soap_accounts s ON s.network_code=m.network_code LEFT JOIN channels c ON c.id=m.channel_id WHERE m.notes NOT LIKE '"+deletedLinkMarker+"%' AND "+currentLinkSQL("m.network_code", "m.domain")+" ORDER BY m.network_code,m.domain")
	if err != nil {
		return err
	}
	channels, err := queryMaps(a.db, "SELECT id,name FROM channels WHERE status='active' ORDER BY name")
	if err != nil {
		return err
	}
	assignments, err := queryMaps(a.db, `SELECT cd.domain,cd.gam_account_id gamAccountId,c.id channelId,c.name channelName FROM channel_domains cd
        JOIN channels c ON c.id=cd.channel_id WHERE c.status='active' ORDER BY cd.domain`)
	if err != nil {
		return err
	}
	domainAssignments, err := queryMaps(a.db, "SELECT d.root_domain rootDomain,d.channel_id channelId,c.name channelName,d.effective_from effectiveFrom FROM gam_domain_channel_assignments d JOIN channels c ON c.id=d.channel_id WHERE c.status='active' ORDER BY d.root_domain,d.effective_from")
	if err != nil {
		return err
	}
	writeJSON(w, 200, map[string]any{"ok": true, "items": items, "channels": channels, "assignments": assignments, "domainAssignments": domainAssignments})
	return nil
}

type linkFields struct {
	account                             map[string]any
	network, domain, monitorJSON, notes string
	channel                             any
}

func (a *app) parseLinkFields(input map[string]any) (linkFields, error) {
	account, err := a.gamAccount(fieldID(input, "gamAccountId"))
	if err != nil || account["status"] != "active" {
		return linkFields{}, errors.New("invalid_gam_account_status")
	}
	domain, err := gamSiteDomain(fieldString(input, "domain"))
	if err != nil {
		return linkFields{}, errors.New("invalid_link_domain")
	}
	rawMonitors := array(input["monitorDomains"])
	if input["monitorDomains"] != nil && rawMonitors == nil {
		return linkFields{}, errors.New("invalid_monitor_domain")
	}
	if len(rawMonitors) > 20 {
		return linkFields{}, errors.New("invalid_monitor_domain")
	}
	monitors, seen := make([]string, 0, len(rawMonitors)), map[string]bool{}
	for _, value := range rawMonitors {
		monitor, err := gamSiteDomain(importString(value))
		if err != nil {
			return linkFields{}, errors.New("invalid_monitor_domain")
		}
		if !seen[monitor] {
			monitors, seen[monitor] = append(monitors, monitor), true
		}
	}
	encoded, _ := json.Marshal(monitors)
	notes := fieldString(input, "notes")
	if len(notes) > 2000 {
		return linkFields{}, errors.New("invalid_link_metadata")
	}
	var channel any
	if input["channelId"] != nil {
		id := fieldID(input, "channelId")
		if id == 0 || !a.exists("SELECT id FROM channels WHERE id=? AND status='active'", id) {
			return linkFields{}, errors.New("invalid_channel_id")
		}
		channel = id
	}
	return linkFields{account: account, network: importString(account["network_code"]), domain: domain, monitorJSON: string(encoded), notes: notes, channel: channel}, nil
}

func (a *app) createLinkMetadata(w http.ResponseWriter, r *http.Request) error {
	input, ok := bodyMap(w, r)
	if !ok {
		return nil
	}
	fields, err := a.parseLinkFields(input)
	if err != nil {
		return err
	}
	if a.exists("SELECT 1 FROM link_metadata WHERE network_code=? AND domain=? AND notes NOT LIKE '"+deletedLinkMarker+"%'", fields.network, fields.domain) {
		return errors.New("link_already_exists")
	}
	if a.exists("SELECT 1 FROM link_metadata WHERE network_code=? AND domain=? AND notes LIKE '"+deletedLinkMarker+"%'", fields.network, fields.domain) {
		if _, err = a.db.Exec("UPDATE link_metadata SET is_manual=1,channel_assigned=1,monitor_domains_json=?,channel_id=?,notes=?,updated_by=?,updated_at=CURRENT_TIMESTAMP WHERE network_code=? AND domain=?", fields.monitorJSON, fields.channel, fields.notes, currentUser(r).Email, fields.network, fields.domain); err != nil {
			return err
		}
		a.audit(currentUser(r).Email, "gam.link_create", "link", fields.network+":"+fields.domain, "{}", clientIP(r))
		a.invalidateReportCache()
		writeJSON(w, 201, map[string]any{"ok": true})
		return nil
	}
	_, main, _ := domainInfo(fields.domain)
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if main != fields.domain {
		if _, err = tx.Exec(insertOnce(`INSERT INTO link_metadata(network_code,domain,is_manual,channel_assigned,updated_by)
            VALUES(?,?,1,1,?)`, "domain"), fields.network, main, currentUser(r).Email); err != nil {
			return err
		}
	}
	_, err = tx.Exec(`INSERT INTO link_metadata(network_code,domain,is_manual,channel_assigned,monitor_domains_json,channel_id,notes,updated_by)
        VALUES(?,?,1,1,?,?,?,?)`, fields.network, fields.domain, fields.monitorJSON, fields.channel, fields.notes, currentUser(r).Email)
	if err != nil {
		if duplicateDatabaseKey(err) {
			return errors.New("link_already_exists")
		}
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	if err = a.clearDeletedLink(r.Context(), fields.network, fields.domain); err != nil {
		return err
	}
	a.audit(currentUser(r).Email, "gam.link_create", "link", fields.network+":"+fields.domain, "{}", clientIP(r))
	a.invalidateReportCache()
	response := map[string]any{"ok": true}
	if sync, _ := input["syncToGam"].(bool); sync {
		response["sync"] = a.linkSiteSyncResult(r, fields)
	}
	writeJSON(w, 201, response)
	return nil
}

// Evaluate against the old owner before the MySQL upsert assigns channel_id.
func linkStartDateSQL() string {
	return "CASE WHEN link_metadata.channel_assigned=1 AND link_metadata.channel_id IS NULL THEN " + dbSQL("date('now','+8 hours')", "DATE(UTC_TIMESTAMP()+INTERVAL 8 HOUR)") + " ELSE link_metadata.channel_start_date END"
}

func (a *app) updateLinkMetadata(w http.ResponseWriter, r *http.Request) error {
	input, ok := bodyMap(w, r)
	if !ok {
		return nil
	}
	fields, err := a.parseLinkFields(input)
	if err != nil {
		return err
	}
	originalNetwork := fieldString(input, "originalNetworkCode")
	originalDomain, err := gamSiteDomain(fieldString(input, "originalDomain"))
	if err != nil {
		return errors.New("invalid_link_domain")
	}
	existing, err := firstMap(a.db, "SELECT is_manual FROM link_metadata WHERE network_code=? AND domain=?", originalNetwork, originalDomain)
	if err != nil {
		return err
	}
	manual := existing != nil && intMap(existing, "is_manual") == 1 && fieldString(input, "siteName") == ""
	if !manual {
		if originalNetwork != fields.network || originalDomain != fields.domain {
			return errors.New("invalid_gam_site_move")
		}
		token, err := a.tokenFor(r.Context(), fields.account)
		if err != nil {
			return err
		}
		siteName := fieldString(input, "siteName")
		site, err := a.getGamSite(r, fields.network, token, siteName)
		if err != nil {
			return err
		}
		if site["name"] != siteName || normalizedDomain(importString(site["url"])) != fields.domain {
			return errors.New("invalid_gam_site_domain")
		}
		_, err = a.db.Exec(`INSERT INTO link_metadata(network_code,domain,is_manual,channel_assigned,monitor_domains_json,channel_id,notes,updated_by)
            VALUES(?,?,0,1,?,?,?,?)`+onConflictUpdate("network_code,domain", "channel_start_date="+linkStartDateSQL()+`,channel_assigned=1,is_manual=0,monitor_domains_json=excluded.monitor_domains_json,channel_id=excluded.channel_id,notes=excluded.notes,
            updated_by=excluded.updated_by,updated_at=CURRENT_TIMESTAMP`),
			fields.network, fields.domain, fields.monitorJSON, fields.channel, fields.notes, currentUser(r).Email)
	} else {
		if (originalNetwork != fields.network || originalDomain != fields.domain) &&
			a.exists("SELECT 1 FROM link_metadata WHERE network_code=? AND domain=?", fields.network, fields.domain) {
			return errors.New("link_already_exists")
		}
		_, err = a.db.Exec("UPDATE link_metadata SET channel_start_date="+linkStartDateSQL()+`,channel_assigned=1,network_code=?,domain=?,monitor_domains_json=?,channel_id=?,
            notes=?,updated_by=?,updated_at=CURRENT_TIMESTAMP WHERE network_code=? AND domain=? AND is_manual=1`,
			fields.network, fields.domain, fields.monitorJSON, fields.channel, fields.notes, currentUser(r).Email, originalNetwork, originalDomain)
	}
	if err != nil {
		if duplicateDatabaseKey(err) {
			return errors.New("link_already_exists")
		}
		return err
	}
	if err = a.clearDeletedLink(r.Context(), fields.network, fields.domain); err != nil {
		return err
	}
	a.audit(currentUser(r).Email, "gam.link_update", "link", fields.network+":"+fields.domain, "{}", clientIP(r))
	a.invalidateReportCache()
	writeJSON(w, 200, map[string]any{"ok": true})
	return nil
}

type channelLinkAssignment struct {
	network, domain string
	txt             *string
}

func (a *app) validateChannelLinkAssignment(r *http.Request, input map[string]any) (channelLinkAssignment, error) {
	fields, err := a.parseLinkFields(map[string]any{"gamAccountId": input["gamAccountId"], "domain": input["domain"]})
	if err != nil {
		return channelLinkAssignment{}, err
	}
	assignment := channelLinkAssignment{network: fields.network, domain: fields.domain}
	hidden, err := a.observedElsewhere(r.Context(), fields.network)
	if err != nil {
		return channelLinkAssignment{}, err
	}
	if hidden[fields.domain] {
		return channelLinkAssignment{}, errors.New("invalid_gam_site_domain")
	}
	if value, provided := input["adxTxt"]; provided {
		txt, ok := value.(string)
		if !ok || len(strings.TrimSpace(txt)) > 16000 {
			return channelLinkAssignment{}, errors.New("invalid_link_txt")
		}
		trimmed := strings.TrimSpace(txt)
		assignment.txt = &trimmed
	}
	known := a.exists("SELECT 1 FROM link_metadata WHERE network_code=? AND domain=? UNION ALL SELECT 1 FROM revenue_facts WHERE domain=?"+noCaseSQL+" AND source_file LIKE ? LIMIT 1", fields.network, fields.domain, fields.domain, "gam-rest:"+fields.network+":%")
	if !known {
		siteName := fieldString(input, "siteName")
		if siteName == "" {
			return channelLinkAssignment{}, errors.New("invalid_gam_site_domain")
		}
		token, err := a.tokenFor(r.Context(), fields.account)
		if err != nil {
			return channelLinkAssignment{}, err
		}
		site, err := a.getGamSite(r, fields.network, token, siteName)
		if err != nil {
			return channelLinkAssignment{}, err
		}
		if site["name"] != siteName || normalizedDomain(importString(site["url"])) != fields.domain {
			return channelLinkAssignment{}, errors.New("invalid_gam_site_domain")
		}
	}
	return assignment, nil
}

func (a *app) assignChannelLink(w http.ResponseWriter, r *http.Request) error {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	input, ok := bodyMap(w, r)
	if !ok {
		return nil
	}
	channelID := pathID(r)
	if !a.exists("SELECT 1 FROM channels WHERE id=? AND status='active'", channelID) {
		return errors.New("invalid_channel_id")
	}
	inputs := []any{input}
	if links, batch := input["links"]; batch {
		inputs = array(links)
		if len(inputs) < 1 || len(inputs) > 50 {
			return errors.New("invalid_link_batch_size")
		}
	}
	assignments := make([]channelLinkAssignment, 0, len(inputs))
	seen := make(map[string]bool, len(inputs))
	for index, value := range inputs {
		assignment, err := a.validateChannelLinkAssignment(r, object(value))
		if err != nil {
			if len(inputs) == 1 {
				return err
			}
			return fmt.Errorf("%w (item %d)", err, index+1)
		}
		key := assignment.network + ":" + assignment.domain
		if seen[key] {
			return fmt.Errorf("duplicate_link_assignment (item %d)", index+1)
		}
		seen[key] = true
		assignments = append(assignments, assignment)
	}

	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	actor := currentUser(r).Email
	pendingOnly, _ := input["pendingOnly"].(bool)
	for _, assignment := range assignments {
		if pendingOnly {
			result, err := tx.ExecContext(r.Context(), "UPDATE link_metadata SET channel_start_date="+linkStartDateSQL()+",channel_id=?,channel_assigned=1,updated_by=?,updated_at=CURRENT_TIMESTAMP WHERE network_code=? AND domain=? AND channel_assigned=1 AND channel_id IS NULL", channelID, actor, assignment.network, assignment.domain)
			if err != nil {
				return err
			}
			n, err := result.RowsAffected()
			if err != nil {
				return err
			}
			if n != 1 {
				writeError(w, 409, "link_already_assigned")
				return nil
			}
		} else {
			result, err := tx.ExecContext(r.Context(), `INSERT INTO link_metadata(network_code,domain,channel_id,channel_assigned,adx_txt,updated_by)
			SELECT ?,?,c.id,1,COALESCE(?,''),? FROM channels c WHERE c.id=? AND c.status='active'`+onConflictUpdate("network_code,domain", "channel_start_date="+linkStartDateSQL()+`,channel_id=excluded.channel_id,channel_assigned=1,
			adx_txt=COALESCE(?,link_metadata.adx_txt),updated_by=excluded.updated_by,updated_at=CURRENT_TIMESTAMP`),
				assignment.network, assignment.domain, assignment.txt, actor, channelID, assignment.txt)
			if err != nil {
				return err
			}
			written, err := result.RowsAffected()
			if err != nil {
				return err
			}
			if written != 1 && !(mysqlBackend && written == 2) {
				return errors.New("invalid_channel_id")
			}
		}
		if _, err = tx.ExecContext(r.Context(), `INSERT INTO audit_logs(actor_email,action,target_type,target_id,detail,ip)
			VALUES(?,'channel.link_assigned','channel',?,?,?)`, actor, channelID, assignment.network+":"+assignment.domain, clientIP(r)); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	a.invalidateReportCache()
	writeJSON(w, 200, map[string]any{"ok": true, "assigned": len(assignments)})
	return nil
}
