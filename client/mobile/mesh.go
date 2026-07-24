package mobile

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/Hemantabhusal/mesh_code/client/internal/chat"
	"github.com/Hemantabhusal/mesh_code/client/internal/contact"
	"github.com/Hemantabhusal/mesh_code/client/internal/history"
	"github.com/Hemantabhusal/mesh_code/client/internal/nodeapi"
	"github.com/Hemantabhusal/mesh_code/client/internal/profile"
	"github.com/Hemantabhusal/mesh_code/client/internal/security"
)

const requestTimeout = 4 * time.Second

type jsonContact struct {
	UserHash string `json:"user_hash"`
	Name     string `json:"name"`
}

type jsonMessage struct {
	ID        string `json:"id"`
	Direction string `json:"direction"`
	Body      string `json:"body"`
	State     string `json:"state"`
	Timestamp int64  `json:"timestamp"`
}

var (
	mu         sync.Mutex
	identity   *security.Identity
	hstore     *history.Store
	dService   *chat.DirectService
	csStore    *contact.Store
	nClient    *nodeapi.Client
	peerNodeID uint16
	localNode  uint16
	started    bool
	registered bool
)

// Start initializes the mesh backend. Call once when the app launches.
func Start(profileDir, nodeURL string, peerNode int) error {
	mu.Lock()
	defer mu.Unlock()

	if started {
		return nil
	}
	if peerNode <= 0 || peerNode >= 65535 {
		return fmt.Errorf("peer node ID must be 1..65534")
	}

	store := contact.NewStore(profileDir)
	csStore = &store

	id, err := profile.NewStore(profileDir).LoadOrCreate()
	if err != nil {
		return fmt.Errorf("load identity: %w", err)
	}
	identity = id

	hs, err := history.Open(profileDir)
	if err != nil {
		return fmt.Errorf("open message history: %w", err)
	}
	hstore = hs

	nc, err := nodeapi.New(nodeURL, nil)
	if err != nil {
		return fmt.Errorf("create node client: %w", err)
	}
	nClient = nc

	peerNodeID = uint16(peerNode)
	dService = chat.NewDirectService(identity, *csStore, hstore, nc, peerNodeID)
	started = true
	return nil
}

// Stop shuts down the backend.
func Stop() {
	mu.Lock()
	defer mu.Unlock()

	registered = false
	started = false
	localNode = 0

	if hstore != nil {
		_ = hstore.Close()
		hstore = nil
	}
	dService = nil
	nClient = nil
	csStore = nil
	identity = nil
}

// MyIdentity returns the local user's 16-character hex hash.
func MyIdentity() string {
	mu.Lock()
	defer mu.Unlock()
	if identity == nil {
		return ""
	}
	hash := identity.UserHash()
	return hex.EncodeToString(hash[:])
}

// ConnectNode registers with the local Heltec AP and returns a JSON status
// string. The device must already be connected to the MeshNode Wi-Fi network.
func ConnectNode() (string, error) {
	mu.Lock()
	defer mu.Unlock()

	if nClient == nil || identity == nil {
		return "", fmt.Errorf("mesh client is not started")
	}

	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()

	status, err := nClient.Status(ctx)
	if err != nil {
		registered = false
		return "", fmt.Errorf("contact node: %w", err)
	}
	if !status.RadioReady {
		registered = false
		return "", fmt.Errorf("node %d radio is unavailable", status.NodeID)
	}

	sessionBytes := make([]byte, 16)
	if _, err := rand.Read(sessionBytes); err != nil {
		return "", fmt.Errorf("generate session: %w", err)
	}

	if err := nClient.Register(ctx, [8]byte(identity.UserHash()), hex.EncodeToString(sessionBytes)); err != nil {
		registered = false
		return "", fmt.Errorf("register with node: %w", err)
	}

	localNode = status.NodeID
	registered = true

	encoded, _ := json.Marshal(map[string]any{
		"node_id":          status.NodeID,
		"firmware_version": status.FirmwareVersion,
		"radio_ready":      status.RadioReady,
		"queue_depth":      status.PersistentQueueDepth,
		"inbox_depth":      status.PersistentInboxDepth,
	})
	return string(encoded), nil
}

// NodeConnected reports whether the device is registered with a Heltec node.
func NodeConnected() bool {
	mu.Lock()
	defer mu.Unlock()
	return registered
}

// ContactsJSON returns all imported trusted contacts as a JSON array string.
func ContactsJSON() (string, error) {
	mu.Lock()
	defer mu.Unlock()

	if csStore == nil || hstore == nil {
		return "", fmt.Errorf("mesh client is not started")
	}

	cards, err := csStore.List()
	if err != nil {
		return "", err
	}

	items := make([]jsonContact, 0, len(cards))
	for _, card := range cards {
		name, nameErr := hstore.ContactName(card.UserHash)
		if nameErr != nil {
			return "", fmt.Errorf("load contact name: %w", nameErr)
		}
		items = append(items, jsonContact{
			UserHash: card.UserHash,
			Name:     name,
		})
	}
	encoded, _ := json.Marshal(items)
	return string(encoded), nil
}

// ImportContactFromJSON imports a contact directly from the JSON text
// obtained by scanning a QR code, without writing it to a file first.
func ImportContactFromJSON(contactJSON, displayName string) error {
	mu.Lock()
	defer mu.Unlock()

	if csStore == nil || hstore == nil {
		return fmt.Errorf("mesh client is not started")
	}

	card, err := contact.Parse([]byte(contactJSON))
	if err != nil {
		return fmt.Errorf("decode scanned contact: %w", err)
	}
	if err := csStore.Save(card); err != nil {
		return fmt.Errorf("save contact: %w", err)
	}
	return hstore.SetContactName(card.UserHash, displayName)
}

// ImportContact reads a QR code PNG and saves the contact.
func ImportContact(imagePath, displayName string) error {
	mu.Lock()
	defer mu.Unlock()

	if csStore == nil || hstore == nil {
		return fmt.Errorf("mesh client is not started")
	}

	card, err := contact.ReadQRImage(imagePath)
	if err != nil {
		return fmt.Errorf("read contact QR: %w", err)
	}
	if err := csStore.Save(card); err != nil {
		return fmt.Errorf("save contact: %w", err)
	}
	return hstore.SetContactName(card.UserHash, displayName)
}

// WriteMyQRImage generates a QR code PNG from the local identity.
func WriteMyQRImage(path string) error {
	mu.Lock()
	defer mu.Unlock()

	if identity == nil {
		return fmt.Errorf("mesh client is not started")
	}
	return contact.WriteQRImage(path, contact.NewCard(identity))
}

// MessagesJSON returns the full conversation as a JSON array string.
func MessagesJSON(peerHash string) (string, error) {
	mu.Lock()
	defer mu.Unlock()

	if hstore == nil {
		return "", fmt.Errorf("mesh client is not started")
	}

	msgs, err := hstore.Messages(peerHash)
	if err != nil {
		return "", err
	}

	items := make([]jsonMessage, len(msgs))
	for i, m := range msgs {
		items[i] = jsonMessage{
			ID:        m.ID,
			Direction: string(m.Direction),
			Body:      m.Body,
			State:     string(m.State),
			Timestamp: m.CreatedAt.UnixMilli(),
		}
	}
	encoded, _ := json.Marshal(items)
	return string(encoded), nil
}

// Send encrypts and submits a message. Returns the message ID.
func Send(peerHash, body string) (string, error) {
	mu.Lock()
	defer mu.Unlock()

	if dService == nil {
		return "", fmt.Errorf("mesh client is not started")
	}
	if !registered {
		return "", fmt.Errorf("not connected to a node")
	}
	if localNode == 0 {
		return "", fmt.Errorf("node ID is unknown; connect first")
	}

	cards, err := csStore.List()
	if err != nil {
		return "", fmt.Errorf("load contacts: %w", err)
	}

	var peerCard *contact.Card
	for i := range cards {
		if cards[i].UserHash == peerHash {
			peerCard = &cards[i]
			break
		}
	}
	if peerCard == nil {
		return "", fmt.Errorf("contact %s not found", peerHash)
	}

	name, _ := hstore.ContactName(peerCard.UserHash)
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()

	msg, err := dService.Send(ctx, localNode, chat.Contact{Card: *peerCard, Name: name}, body)
	if err != nil {
		return "", err
	}
	return msg.ID, nil
}

// CheckMessages drains the node inbox. Returns a JSON summary string.
func CheckMessages() (string, error) {
	mu.Lock()
	defer mu.Unlock()

	if dService == nil {
		return "", fmt.Errorf("mesh client is not started")
	}
	if !registered || localNode == 0 {
		return "", fmt.Errorf("not connected to a node")
	}

	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()

	result, err := dService.Sync(ctx, localNode)
	if err != nil {
		return "", err
	}

	encoded, _ := json.Marshal(map[string]int{
		"received":               result.Received,
		"duplicates":             result.Duplicates,
		"rejected":               result.Rejected,
		"acknowledgements_sent":  result.AcknowledgementsSent,
		"deliveries_confirmed":   result.DeliveriesConfirmed,
	})
	return string(encoded), nil
}
