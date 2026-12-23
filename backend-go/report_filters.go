package main

import (
	"errors"
	"strings"
	"unicode"
)

func reportDomainCondition(raw, mode string) (string, []any, error) {
	if strings.TrimSpace(raw) == "" {
		return "", nil, nil
	}
	if len(raw) > 4096 {
		return "", nil, errors.New("invalid_report_domain")
	}
	parts := strings.FieldsFunc(raw, func(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune(",，;；", r) })
	if len(parts) > 20 {
		return "", nil, errors.New("invalid_report_domain")
	}
	seen := map[string]bool{}
	matches, args := []string{}, []any{}
	for _, part := range parts {
		domain := normalizedDomain(part)
		if len(part) > 253 || len(domain) > 253 || domain == "" {
			return "", nil, errors.New("invalid_report_domain")
		}
		if seen[domain] {
			continue
		}
		seen[domain] = true
		expression := mappedDomainSQL("rf")
		if mode == "contains" {
			matches = append(matches, "INSTR(LOWER("+expression+"),LOWER(?))>0")
		} else {
			matches = append(matches, expression+"=?"+noCaseSQL)
		}
		args = append(args, domain)
	}
	if len(matches) == 0 {
		return "", nil, nil
	}
	return "(" + strings.Join(matches, " OR ") + ")", args, nil
}
