package main

import (
	"strings"
	"testing"
	"time"
)

func TestCoverageUnitWindowsUseRequestedIntervals(t *testing.T) {
	now := time.Date(2026, 12, 22, 8, 35, 0, 0, time.UTC)
	for cadence, hours := range map[string]int{"two_hours": 2, "six_hours": 6, "twelve_hours": 12, "day": 24, "three_days": 72, "week": 168} {
		window, err := coverageUnitWindowAt("UTC", now, cadence)
		if err != nil || window.End.Sub(window.Start) != time.Duration(hours-1)*time.Hour || window.Start.Sub(window.BaselineEnd) != time.Hour {
			t.Fatalf("cadence=%s window=%+v error=%v", cadence, window, err)
		}
	}
}

func TestCoverageUnitMessageListsChannelAndUnitUnderDomain(t *testing.T) {
	window, err := coverageUnitWindowAt("UTC", time.Date(2026, 12, 22, 8, 35, 0, 0, time.UTC), "six_hours")
	if err != nil {
		t.Fatal(err)
	}
	message := coverageUnitAlertMessage(map[string]any{"name": "GAM", "network_code": "123"}, "Rinser", "UTC", window, []coverageUnitNotice{{Domain: "news.example.test", AdUnitID: "456", AdUnit: "home_banner_01", Before: coverageCount{Requests: 1000, Matched: 800}, After: coverageCount{Requests: 1000, Matched: 300}}}, time.Now())
	for _, expected := range []string{"渠道：Rinser", "子域名：news.example.test", "广告单元：home_banner_01（ID 456）", "6小时"} {
		if !strings.Contains(message, expected) {
			t.Fatalf("message missing %q: %s", expected, message)
		}
	}
}
