package metrics

import (
	"encoding/csv"
	"os"
	"testing"
	"time"
)

func TestLoggerWritesHeaderOnceAndFormatsMetadata(t *testing.T) {
	dir := t.TempDir()
	logger := NewLogger(dir)

	fixedTime := time.Date(2026, time.December, 20, 8, 0, 0, 0, time.UTC)
	if err := logger.Record(Entry{
		Timestamp:      fixedTime,
		Event:          "msg_sent",
		NodeID:         2,
		PeerNodeID:     3,
		PeerHash:       "ca3f43eb00112233",
		MessageID:      "00112233445566778899aabbccddeeff",
		PlaintextBytes: 18,
		PacketBytes:    122,
	}); err != nil {
		t.Fatalf("Record(sent) error = %v", err)
	}
	if err := logger.Record(Entry{
		Timestamp:    fixedTime.Add(1450 * time.Millisecond),
		Event:        "msg_delivered",
		NodeID:       2,
		PeerNodeID:   3,
		PeerHash:     "ca3f43eb00112233",
		MessageID:    "00112233445566778899aabbccddeeff",
		HasLatency:   true,
		LatencyMs:    1450,
		HasSignal:    true,
		RSSIDbm:      -42.5,
		SNRDb:        11.2,
		TxDurationMs: 214,
		TxPackets:    5,
		RxPackets:    4,
		CADBusyEvents: 1,
	}); err != nil {
		t.Fatalf("Record(delivered) error = %v", err)
	}

	file, err := os.Open(logger.Path())
	if err != nil {
		t.Fatalf("Open(metrics.csv) error = %v", err)
	}
	defer file.Close()

	rows, err := csv.NewReader(file).ReadAll()
	if err != nil {
		t.Fatalf("ReadAll() error = %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("row count = %d, want 3 (header + 2 entries)", len(rows))
	}
	if rows[0][1] != "event" || rows[0][8] != "latency_ms" || rows[0][9] != "rssi_dbm" {
		t.Fatalf("unexpected header: %v", rows[0])
	}
	if rows[1][1] != "msg_sent" || rows[1][6] != "18" || rows[1][7] != "122" || rows[1][8] != "" || rows[1][9] != "" {
		t.Fatalf("unexpected sent row: %v", rows[1])
	}
	if rows[2][1] != "msg_delivered" || rows[2][8] != "1450" || rows[2][9] != "-42.5" || rows[2][10] != "11.2" || rows[2][11] != "214" {
		t.Fatalf("unexpected delivered row: %v", rows[2])
	}
}

func TestNilLoggerIsNoOp(t *testing.T) {
	var logger *Logger
	if err := logger.Record(Entry{Event: "noop"}); err != nil {
		t.Fatalf("nil Logger.Record() error = %v", err)
	}
}
