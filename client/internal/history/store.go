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
	StateWaitingForNode State = "waiting_for_node"
	StateQueuedOnNode   State = "queued_on_node"
	StateSent           State = "sent"
	StateDelivered      State = "delivered"
	StateFailed         State = "failed"
	StateExpired        State = "expired"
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
		State:     StateWaitingForNode,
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

func newMessageID() (string, error) {
	encoded := make([]byte, 16)
	if _, err := rand.Read(encoded); err != nil {
		return "", fmt.Errorf("generate message ID: %w", err)
	}
	return hex.EncodeToString(encoded), nil
}
