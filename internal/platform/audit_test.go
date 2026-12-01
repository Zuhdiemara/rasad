package platform

import (
	"encoding/json"
	"testing"
	"time"
)

func TestAuditChainDetectsTampering(t *testing.T) {
	now := time.Now().UTC()
	first := newAuditRecord(1, "", "route.decision", "tr_1", map[string]bool{"allowed": true}, now)
	second := newAuditRecord(2, first.Hash, "deployment.requested", "dep_1", map[string]string{"status": "pending"}, now.Add(time.Second))
	if result := verifyAuditRecords([]AuditRecord{first, second}); !result.Valid {
		t.Fatal("valid chain rejected")
	}
	second.Payload = json.RawMessage(`{"status":"approved"}`)
	if result := verifyAuditRecords([]AuditRecord{first, second}); result.Valid || result.BrokenAt != 2 {
		t.Fatalf("tamper missed: %#v", result)
	}
}
