package history

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	_ "modernc.org/sqlite"
)

const (
	databaseFileName = "mesh.db"
	MaxMessageBytes  = 100
)

type Direction string

const (
	DirectionIncoming Direction = "incoming"
	DirectionOutgoing Direction = "outgoing"
)

type State string

const (
	StateSubmitting   State = "submitting"
	StateQueuedOnNode State = "queued_on_node"
	StateTransmitting State = "transmitting"
	StateWaitingAck   State = "waiting_ack"
	StateDelivered    State = "delivered"
	StateReceived     State = "received"
	StateFailed       State = "failed"
	StateExpired      State = "expired"
)

type Message struct {
	ID        string
	PeerHash  string
	Direction Direction
	Body      string
	State     State
	CreatedAt time.Time
}

type Store struct {
	database *sql.DB
}

func Open(directory string) (*Store, error) {
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return nil, fmt.Errorf("create client data directory: %w", err)
	}
	path := filepath.Join(directory, databaseFileName)
	database, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open message database: %w", err)
	}
	database.SetMaxOpenConns(1)

	store := &Store{database: database}
	if err := store.initialize(); err != nil {
		database.Close()
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		database.Close()
		return nil, fmt.Errorf("restrict message database: %w", err)
	}
	return store, nil
}

func (s *Store) Close() error {
	if s == nil || s.database == nil {
		return nil
	}
	return s.database.Close()
}

func (s *Store) SetContactName(userHash, displayName string) error {
	if err := validateUserHash(userHash); err != nil {
		return err
	}
	displayName = strings.TrimSpace(displayName)
	if displayName == "" {
		return fmt.Errorf("contact name cannot be empty")
	}
	if len([]rune(displayName)) > 64 {
		return fmt.Errorf("contact name exceeds 64 characters")
	}
	_, err := s.database.Exec(`
		INSERT INTO contact_names (user_hash, display_name)
		VALUES (?, ?)
		ON CONFLICT(user_hash) DO UPDATE SET display_name = excluded.display_name
	`, strings.ToLower(userHash), displayName)
	if err != nil {
		return fmt.Errorf("save contact name: %w", err)
	}
	return nil
}

func (s *Store) ContactName(userHash string) (string, error) {
	if err := validateUserHash(userHash); err != nil {
		return "", err
	}
	var displayName string
	err := s.database.QueryRow(
		`SELECT display_name FROM contact_names WHERE user_hash = ?`,
		strings.ToLower(userHash),
	).Scan(&displayName)
	if errors.Is(err, sql.ErrNoRows) {
		return "Contact " + userHash[len(userHash)-8:], nil
	}
	if err != nil {
		return "", fmt.Errorf("load contact name: %w", err)
	}
	return displayName, nil
}

func (s *Store) AddOutgoing(peerHash, body string) (Message, error) {
	if err := validateUserHash(peerHash); err != nil {
		return Message{}, err
	}
	body = strings.TrimSpace(body)
	if body == "" {
		return Message{}, fmt.Errorf("message cannot be empty")
	}
	if len([]byte(body)) > MaxMessageBytes {
		return Message{}, fmt.Errorf("message exceeds %d bytes", MaxMessageBytes)
	}
	id, err := newMessageID()
	if err != nil {
		return Message{}, err
	}
	message := Message{
		ID:        id,
		PeerHash:  strings.ToLower(peerHash),
		Direction: DirectionOutgoing,
		Body:      body,
		State:     StateSubmitting,
		CreatedAt: time.Now().UTC().Truncate(time.Millisecond),
	}
	_, err = s.database.Exec(`
		INSERT INTO messages (id, peer_hash, direction, body, state, created_at_ms)
		VALUES (?, ?, ?, ?, ?, ?)
	`, message.ID, message.PeerHash, message.Direction, message.Body, message.State, message.CreatedAt.UnixMilli())
	if err != nil {
		return Message{}, fmt.Errorf("store outgoing message: %w", err)
	}
	return message, nil
}

// UpdateOutgoingState applies a compare-and-set transition so stale callers
// cannot overwrite a newer delivery state.
func (s *Store) UpdateOutgoingState(id string, expected, next State) error {
	if err := validateMessageID(id); err != nil {
		return err
	}
	if !validState(expected) || !validState(next) || expected == next ||
		!validOutgoingTransition(expected, next) {
		return fmt.Errorf("invalid message state transition from %q to %q", expected, next)
	}
	result, err := s.database.Exec(`
		UPDATE messages
		SET state = ?
		WHERE id = ? AND direction = ? AND state = ?
	`, next, strings.ToLower(id), DirectionOutgoing, expected)
	if err != nil {
		return fmt.Errorf("update outgoing message state: %w", err)
	}
	updated, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read updated message count: %w", err)
	}
	if updated != 1 {
		return fmt.Errorf("outgoing message %s is not in state %q", id, expected)
	}
	return nil
}

// ReconcileOutgoingState advances a local row from node transport evidence.
// Missing rows and repeated/stale statuses are harmless during reconnect sync.
func (s *Store) ReconcileOutgoingState(id string, next State) (bool, error) {
	if err := validateMessageID(id); err != nil {
		return false, err
	}
	if !validState(next) || next == StateReceived {
		return false, fmt.Errorf("invalid outgoing reconciliation state %q", next)
	}

	var current State
	err := s.database.QueryRow(
		`SELECT state FROM messages WHERE id = ? AND direction = ?`,
		strings.ToLower(id),
		DirectionOutgoing,
	).Scan(&current)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("load outgoing message state: %w", err)
	}
	// An authenticated delivery acknowledgement is stronger evidence than an
	// earlier local failure or retry expiry, so it may correct a terminal row.
	if current == next || (terminalOutgoingState(current) && next != StateDelivered) ||
		!validReconciledTransition(current, next) {
		return false, nil
	}

	result, err := s.database.Exec(
		`UPDATE messages SET state = ? WHERE id = ? AND direction = ? AND state = ?`,
		next,
		strings.ToLower(id),
		DirectionOutgoing,
		current,
	)
	if err != nil {
		return false, fmt.Errorf("reconcile outgoing message state: %w", err)
	}
	updated, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("read reconciled message count: %w", err)
	}
	return updated == 1, nil
}

// OutgoingBelongsTo checks delivery acknowledgement ownership without loading
// the peer's full conversation into memory.
func (s *Store) OutgoingBelongsTo(messageID, peerHash string) (bool, error) {
	if err := validateMessageID(messageID); err != nil {
		return false, err
	}
	if err := validateUserHash(peerHash); err != nil {
		return false, err
	}

	var exists bool
	err := s.database.QueryRow(`
		SELECT EXISTS (
			SELECT 1
			FROM messages
			WHERE id = ? AND peer_hash = ? AND direction = ?
		)
	`, strings.ToLower(messageID), strings.ToLower(peerHash), DirectionOutgoing).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check outgoing message ownership: %w", err)
	}
	return exists, nil
}

// AddIncoming stores an authenticated plaintext once for each sender and
// network message ID. The composite row key doubles as persistent replay state.
func (s *Store) AddIncoming(
	peerHash string,
	messageID string,
	body string,
	sentAt time.Time,
) (Message, bool, error) {
	if err := validateUserHash(peerHash); err != nil {
		return Message{}, false, err
	}
	if err := validateMessageID(messageID); err != nil {
		return Message{}, false, err
	}
	if strings.TrimSpace(body) == "" {
		return Message{}, false, fmt.Errorf("message cannot be empty")
	}
	if !utf8.ValidString(body) {
		return Message{}, false, fmt.Errorf("message must contain valid UTF-8")
	}
	if len([]byte(body)) > MaxMessageBytes {
		return Message{}, false, fmt.Errorf("message exceeds %d bytes", MaxMessageBytes)
	}
	if sentAt.UnixMilli() < 0 {
		return Message{}, false, fmt.Errorf("message timestamp precedes Unix epoch")
	}

	peerHash = strings.ToLower(peerHash)
	messageID = strings.ToLower(messageID)
	message := Message{
		ID:        peerHash + ":" + messageID,
		PeerHash:  peerHash,
		Direction: DirectionIncoming,
		Body:      body,
		State:     StateReceived,
		CreatedAt: sentAt.UTC().Truncate(time.Millisecond),
	}
	result, err := s.database.Exec(`
		INSERT OR IGNORE INTO messages
			(id, peer_hash, direction, body, state, created_at_ms)
		VALUES (?, ?, ?, ?, ?, ?)
	`, message.ID, message.PeerHash, message.Direction, message.Body, message.State, message.CreatedAt.UnixMilli())
	if err != nil {
		return Message{}, false, fmt.Errorf("store incoming message: %w", err)
	}
	inserted, err := result.RowsAffected()
	if err != nil {
		return Message{}, false, fmt.Errorf("read inserted message count: %w", err)
	}
	if inserted == 0 {
		return Message{}, false, nil
	}
	return message, true, nil
}

// DeleteMessage removes a single locally stored message by its row ID on this
// device only. It does not affect the peer's device or packets on a node.
func (s *Store) DeleteMessage(id string) (bool, error) {
	trimmed := strings.TrimSpace(id)
	if trimmed == "" {
		return false, fmt.Errorf("message ID cannot be empty")
	}
	result, err := s.database.Exec(`DELETE FROM messages WHERE id = ?`, trimmed)
	if err != nil {
		return false, fmt.Errorf("delete message: %w", err)
	}
	removed, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("read deleted message count: %w", err)
	}
	return removed > 0, nil
}

// DeleteMessages removes every locally stored message with one peer, both
// incoming and outgoing. It cannot affect the other user's device or any
// packet still held by a node. Returns the number of rows removed.
func (s *Store) DeleteMessages(peerHash string) (int64, error) {
	if err := validateUserHash(peerHash); err != nil {
		return 0, err
	}
	result, err := s.database.Exec(
		`DELETE FROM messages WHERE peer_hash = ?`, strings.ToLower(peerHash))
	if err != nil {
		return 0, fmt.Errorf("delete conversation messages: %w", err)
	}
	removed, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("read deleted message count: %w", err)
	}
	return removed, nil
}

// DeleteContact removes a peer's local name and all locally stored messages
// with them in one transaction. Returns the number of messages removed.
func (s *Store) DeleteContact(peerHash string) (int64, error) {
	if err := validateUserHash(peerHash); err != nil {
		return 0, err
	}
	peerHash = strings.ToLower(peerHash)
	tx, err := s.database.Begin()
	if err != nil {
		return 0, fmt.Errorf("begin contact deletion: %w", err)
	}
	defer tx.Rollback()

	result, err := tx.Exec(`DELETE FROM messages WHERE peer_hash = ?`, peerHash)
	if err != nil {
		return 0, fmt.Errorf("delete contact messages: %w", err)
	}
	removed, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("read deleted message count: %w", err)
	}
	if _, err := tx.Exec(`DELETE FROM contact_names WHERE user_hash = ?`, peerHash); err != nil {
		return 0, fmt.Errorf("delete contact name: %w", err)
	}
	if _, err := tx.Exec(`DELETE FROM contact_nodes WHERE user_hash = ?`, peerHash); err != nil {
		return 0, fmt.Errorf("delete contact node: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit contact deletion: %w", err)
	}
	return removed, nil
}

// SetContactNode records the node currently hosting a peer (1..65534). The
// locator is learned at pairing time and from authenticated incoming packet
// headers; it is routing metadata only and never affects encryption.
func (s *Store) SetContactNode(userHash string, nodeID uint16) error {
	if err := validateUserHash(userHash); err != nil {
		return err
	}
	if nodeID == 0 || nodeID == ^uint16(0) {
		return fmt.Errorf("peer node ID must be from 1 to 65534")
	}
	_, err := s.database.Exec(`
		INSERT INTO contact_nodes (user_hash, node_id, updated_at_ms)
		VALUES (?, ?, ?)
		ON CONFLICT(user_hash) DO UPDATE SET
			node_id = excluded.node_id,
			updated_at_ms = excluded.updated_at_ms
	`, strings.ToLower(userHash), int(nodeID), time.Now().UTC().UnixMilli())
	if err != nil {
		return fmt.Errorf("save contact node: %w", err)
	}
	return nil
}

// ContactNode returns the learned node ID for a peer, or 0 when unknown.
func (s *Store) ContactNode(userHash string) (uint16, error) {
	if err := validateUserHash(userHash); err != nil {
		return 0, err
	}
	var nodeID int
	err := s.database.QueryRow(
		`SELECT node_id FROM contact_nodes WHERE user_hash = ?`,
		strings.ToLower(userHash),
	).Scan(&nodeID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("load contact node: %w", err)
	}
	if nodeID < 0 || nodeID > int(^uint16(0)) {
		return 0, fmt.Errorf("stored contact node %d is out of range", nodeID)
	}
	return uint16(nodeID), nil
}

// MessageCreatedAt returns the original creation timestamp of a stored message
// (used for computing end-to-end delivery latency metrics).
func (s *Store) MessageCreatedAt(messageID string) (time.Time, bool, error) {
	if err := validateMessageID(messageID); err != nil {
		return time.Time{}, false, err
	}
	var createdAtMs int64
	err := s.database.QueryRow(
		`SELECT created_at_ms FROM messages WHERE id = ?`,
		strings.ToLower(messageID),
	).Scan(&createdAtMs)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, fmt.Errorf("load message timestamp: %w", err)
	}
	return time.UnixMilli(createdAtMs).UTC(), true, nil
}

func (s *Store) Messages(peerHash string) ([]Message, error) {
	if err := validateUserHash(peerHash); err != nil {
		return nil, err
	}
	rows, err := s.database.Query(`
		SELECT id, peer_hash, direction, body, state, created_at_ms
		FROM messages
		WHERE peer_hash = ?
		ORDER BY created_at_ms ASC, id ASC
	`, strings.ToLower(peerHash))
	if err != nil {
		return nil, fmt.Errorf("load conversation messages: %w", err)
	}
	defer rows.Close()

	messages := make([]Message, 0)
	for rows.Next() {
		var message Message
		var createdAtMilliseconds int64
		if err := rows.Scan(
			&message.ID,
			&message.PeerHash,
			&message.Direction,
			&message.Body,
			&message.State,
			&createdAtMilliseconds,
		); err != nil {
			return nil, fmt.Errorf("scan conversation message: %w", err)
		}
		message.CreatedAt = time.UnixMilli(createdAtMilliseconds).UTC()
		messages = append(messages, message)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read conversation messages: %w", err)
	}
	return messages, nil
}

func (s *Store) initialize() error {
	statements := []string{
		`PRAGMA busy_timeout = 5000`,
		`CREATE TABLE IF NOT EXISTS contact_names (
			user_hash TEXT PRIMARY KEY,
			display_name TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS messages (
			id TEXT PRIMARY KEY,
			peer_hash TEXT NOT NULL,
			direction TEXT NOT NULL,
			body TEXT NOT NULL,
			state TEXT NOT NULL,
			created_at_ms INTEGER NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS messages_by_peer_time
			ON messages(peer_hash, created_at_ms, id)`,
		`CREATE TABLE IF NOT EXISTS contact_nodes (
			user_hash TEXT PRIMARY KEY,
			node_id INTEGER NOT NULL,
			updated_at_ms INTEGER NOT NULL
		)`,
	}
	for _, statement := range statements {
		if _, err := s.database.Exec(statement); err != nil {
			return fmt.Errorf("initialize message database: %w", err)
		}
	}
	return nil
}

func validateUserHash(userHash string) error {
	decoded, err := hex.DecodeString(userHash)
	if err != nil || len(decoded) != 8 {
		return fmt.Errorf("user hash must contain exactly 16 hexadecimal characters")
	}
	return nil
}

func validateMessageID(messageID string) error {
	decoded, err := hex.DecodeString(messageID)
	if err != nil || len(decoded) != 16 {
		return fmt.Errorf("message ID must contain exactly 32 hexadecimal characters")
	}
	return nil
}

func validState(state State) bool {
	switch state {
	case StateSubmitting,
		StateQueuedOnNode,
		StateTransmitting,
		StateWaitingAck,
		StateDelivered,
		StateReceived,
		StateFailed,
		StateExpired:
		return true
	default:
		return false
	}
}

func validOutgoingTransition(current, next State) bool {
	switch current {
	case StateSubmitting:
		return next == StateQueuedOnNode || next == StateFailed || next == StateExpired
	case StateQueuedOnNode:
		return next == StateTransmitting || next == StateWaitingAck ||
			next == StateDelivered || next == StateFailed || next == StateExpired
	case StateTransmitting:
		return next == StateWaitingAck || next == StateDelivered ||
			next == StateFailed || next == StateExpired
	case StateWaitingAck:
		return next == StateDelivered || next == StateFailed || next == StateExpired
	default:
		return false
	}
}

func validReconciledTransition(current, next State) bool {
	if next == StateDelivered || next == StateExpired || next == StateFailed {
		return true
	}
	rank := func(state State) int {
		switch state {
		case StateSubmitting:
			return 0
		case StateQueuedOnNode:
			return 1
		case StateTransmitting:
			return 2
		case StateWaitingAck:
			return 3
		default:
			return -1
		}
	}
	return rank(next) > rank(current)
}

func terminalOutgoingState(state State) bool {
	return state == StateDelivered || state == StateFailed || state == StateExpired
}

func newMessageID() (string, error) {
	encoded := make([]byte, 16)
	if _, err := rand.Read(encoded); err != nil {
		return "", fmt.Errorf("generate message ID: %w", err)
	}
	return hex.EncodeToString(encoded), nil
}
