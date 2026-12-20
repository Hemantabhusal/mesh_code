// Package metrics appends metadata-only telemetry rows to metrics.csv inside
// the local client profile directory so desktop and Android runs automatically
// record report-ready performance data (latency, packet sizes, delivery events,
// and node RSSI/SNR/radio counters) without ever writing message plaintext.
package metrics

import (
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const FileName = "metrics.csv"

var csvHeader = []string{
	"timestamp_utc",
	"event",
	"node_id",
	"peer_node_id",
	"peer_hash",
	"message_id",
	"plaintext_bytes",
	"packet_bytes",
	"latency_ms",
	"rssi_dbm",
	"snr_db",
	"tx_duration_ms",
	"tx_packets",
	"rx_packets",
	"rx_crc_errors",
	"cad_busy_events",
	"detail",
}

// Entry is one metadata-only telemetry record. Message plaintext and private
// keys must never be placed in any field.
type Entry struct {
	Timestamp      time.Time
	Event          string
	NodeID         uint16
	PeerNodeID     uint16
	PeerHash       string
	MessageID      string
	PlaintextBytes int
	PacketBytes    int
	HasLatency     bool
	LatencyMs      int64
	HasSignal      bool
	RSSIDbm        float64
	SNRDb          float64
	TxDurationMs   uint32
	TxPackets      uint32
	RxPackets      uint32
	RxCRCErrors    uint32
	CADBusyEvents  uint32
	Detail         string
}

type Logger struct {
	mu   sync.Mutex
	path string
}

// NewLogger creates a background CSV logger targeting <profileDir>/metrics.csv.
func NewLogger(profileDir string) *Logger {
	trimmed := strings.TrimSpace(profileDir)
	if trimmed == "" {
		return nil
	}
	return &Logger{path: filepath.Join(filepath.Clean(trimmed), FileName)}
}

func (l *Logger) Path() string {
	if l == nil {
		return ""
	}
	return l.path
}

// Record appends one telemetry row to metrics.csv. Safe to call on a nil
// Logger or concurrently from multiple goroutines.
func (l *Logger) Record(entry Entry) error {
	if l == nil || l.path == "" {
		return nil
	}
	ts := entry.Timestamp
	if ts.IsZero() {
		ts = time.Now().UTC()
	} else {
		ts = ts.UTC()
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	if err := os.MkdirAll(filepath.Dir(l.path), 0o700); err != nil {
		return fmt.Errorf("create metrics directory: %w", err)
	}
	info, statErr := os.Stat(l.path)
	needHeader := os.IsNotExist(statErr) || (statErr == nil && info.Size() == 0)

	file, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("open metrics file: %w", err)
	}
	defer file.Close()

	writer := csv.NewWriter(file)
	if needHeader {
		if err := writer.Write(csvHeader); err != nil {
			return fmt.Errorf("write metrics header: %w", err)
		}
	}
	if err := writer.Write(formatRow(ts, entry)); err != nil {
		return fmt.Errorf("write metrics row: %w", err)
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return fmt.Errorf("flush metrics row: %w", err)
	}
	return nil
}

func formatRow(ts time.Time, e Entry) []string {
	detail := strings.ReplaceAll(strings.TrimSpace(e.Detail), "\n", " ")
	if len(detail) > 120 {
		detail = detail[:120]
	}
	return []string{
		ts.Format(time.RFC3339Nano),
		e.Event,
		formatUint16(e.NodeID),
		formatUint16(e.PeerNodeID),
		strings.ToLower(strings.TrimSpace(e.PeerHash)),
		strings.ToLower(strings.TrimSpace(e.MessageID)),
		formatPositiveInt(e.PlaintextBytes),
		formatPositiveInt(e.PacketBytes),
		formatLatency(e.HasLatency, e.LatencyMs),
		formatFloat(e.HasSignal, e.RSSIDbm),
		formatFloat(e.HasSignal, e.SNRDb),
		formatUint32(e.TxDurationMs),
		formatUint32(e.TxPackets),
		formatUint32(e.RxPackets),
		formatUint32(e.RxCRCErrors),
		formatUint32(e.CADBusyEvents),
		detail,
	}
}

func formatUint16(v uint16) string {
	if v == 0 {
		return ""
	}
	return strconv.FormatUint(uint64(v), 10)
}

func formatUint32(v uint32) string {
	if v == 0 {
		return ""
	}
	return strconv.FormatUint(uint64(v), 10)
}

func formatPositiveInt(v int) string {
	if v <= 0 {
		return ""
	}
	return strconv.Itoa(v)
}

func formatLatency(present bool, v int64) string {
	if !present {
		return ""
	}
	if v < 0 {
		v = 0
	}
	return strconv.FormatInt(v, 10)
}

func formatFloat(present bool, v float64) string {
	if !present {
		return ""
	}
	return fmt.Sprintf("%.1f", v)
}
