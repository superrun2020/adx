package main

import "testing"

func TestGamOperationStatusIndependentOfEnabled(t *testing.T) {
	for _, status := range []string{"normal", "limited", "unavailable", "unknown"} {
		for _, enabled := range []bool{true, false} {
			meta, err := parseGamMetadata(map[string]any{"operationStatus": status, "enabled": enabled})
			if err != nil || meta.operation != status || (meta.enabled == 1) != enabled {
				t.Fatalf("status=%q enabled=%t: %+v, %v", status, enabled, meta, err)
			}
		}
	}
	if _, err := parseGamMetadata(map[string]any{"operationStatus": "invalid"}); err == nil {
		t.Fatal("invalid operation status accepted")
	}
}
