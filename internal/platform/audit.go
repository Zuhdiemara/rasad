package platform

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"
)

func auditHash(previous, kind, recordID string, payload []byte, createdAt time.Time) string {
	digest := sha256.New()
	_, _ = digest.Write([]byte(previous))
	_, _ = digest.Write([]byte("\x00" + kind + "\x00" + recordID + "\x00"))
	_, _ = digest.Write(payload)
	_, _ = digest.Write([]byte(fmt.Sprintf("\x00%d", createdAt.UTC().UnixNano())))
	return hex.EncodeToString(digest.Sum(nil))
}

func newAuditRecord(sequence int64, previous, kind, recordID string, value any, createdAt time.Time) AuditRecord {
	payload, _ := json.Marshal(value)
	return AuditRecord{Sequence: sequence, Kind: kind, RecordID: recordID, Payload: payload, Previous: previous, Hash: auditHash(previous, kind, recordID, payload, createdAt), CreatedAt: createdAt.UTC()}
}

func verifyAuditRecords(records []AuditRecord) AuditVerification {
	result := AuditVerification{Valid: true, Records: len(records)}
	previous := ""
	for _, record := range records {
		if record.Previous != previous || record.Hash != auditHash(record.Previous, record.Kind, record.RecordID, record.Payload, record.CreatedAt) {
			result.Valid, result.BrokenAt = false, record.Sequence
			return result
		}
		previous, result.LatestHash = record.Hash, record.Hash
	}
	return result
}
