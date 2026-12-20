package nodeapi

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Hemantabhusal/mesh_code/client/internal/protocol"
)

const (
	APIVersion            = 2
	defaultRequestTimeout = 3 * time.Second
	maximumResponseBytes  = 4096
	maximumSessionIDBytes = 64
)

var ErrNotRegistered = errors.New("client is not registered with the node")

type Status struct {
	APIVersion           int     `json:"api_version"`
	FirmwareVersion      string  `json:"firmware_version"`
	NodeID               uint16  `json:"node_id"`
	RadioReady           bool    `json:"radio_ready"`
	RegisteredClients    int     `json:"registered_clients"`
	PersistentQueueDepth int     `json:"persistent_queue_depth"`
	PersistentInboxDepth int     `json:"persistent_inbox_depth"`
	HaveLastRx           bool    `json:"have_last_rx,omitempty"`
	LastRxRSSIDbm        float64 `json:"last_rx_rssi_dbm,omitempty"`
	LastRxSNRDb          float64 `json:"last_rx_snr_db,omitempty"`
	LastTxDurationMs     uint32  `json:"last_tx_duration_ms,omitempty"`
	TxPackets            uint32  `json:"tx_packets,omitempty"`
	RxPackets            uint32  `json:"rx_packets,omitempty"`
	RxCRCErrors          uint32  `json:"rx_crc_errors,omitempty"`
	CADBusyEvents        uint32  `json:"cad_busy_events,omitempty"`
}

type TransportState string

const (
	TransportQueued       TransportState = "queued"
	TransportTransmitting TransportState = "transmitting"
	TransportWaitingAck   TransportState = "waiting_ack"
	TransportExpired      TransportState = "expired"
)

type OutboxStatus struct {
	MessageID string         `json:"message_id"`
	State     TransportState `json:"state"`
}

type Error struct {
	StatusCode int
	Status     string
}

func (e *Error) Error() string {
	if e.Status == "" {
		return fmt.Sprintf("node returned HTTP %d", e.StatusCode)
	}
	return fmt.Sprintf("node returned HTTP %d: %s", e.StatusCode, e.Status)
}

// IsMessageNotFound reports whether the node has already removed the requested
// message. Cleanup endpoints are intentionally safe to retry, so callers may
// treat this response as an idempotent success.
func IsMessageNotFound(err error) bool {
	var nodeError *Error
	return errors.As(err, &nodeError) &&
		nodeError.StatusCode == http.StatusNotFound &&
		nodeError.Status == "message_not_found"
}

type Client struct {
	baseURL    string
	httpClient *http.Client

	mutex        sync.RWMutex
	sessionToken string
}

func New(baseURL string, httpClient *http.Client) (*Client, error) {
	parsed, err := url.ParseRequestURI(strings.TrimSpace(baseURL))
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, fmt.Errorf("invalid node URL %q", baseURL)
	}
	if httpClient == nil {
		// Each Heltec AP uses 192.168.4.1; disable keep-alives so switching
		// between MeshNode APs never reuses a dead TCP socket to the old node.
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.DisableKeepAlives = true
		httpClient = &http.Client{
			Timeout:   defaultRequestTimeout,
			Transport: transport,
		}
	}
	return &Client{
		baseURL:    strings.TrimRight(parsed.String(), "/"),
		httpClient: httpClient,
	}, nil
}

func (c *Client) Status(ctx context.Context) (Status, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/v1/status", nil)
	if err != nil {
		return Status{}, fmt.Errorf("create node status request: %w", err)
	}
	response, body, err := c.do(request)
	if err != nil {
		return Status{}, err
	}
	if response.StatusCode != http.StatusOK {
		return Status{}, responseError(response.StatusCode, body)
	}

	var status Status
	if err := json.Unmarshal(body, &status); err != nil {
		return Status{}, fmt.Errorf("decode node status: %w", err)
	}
	if status.APIVersion != APIVersion || status.NodeID == 0 || status.FirmwareVersion == "" {
		return Status{}, fmt.Errorf("node returned incomplete status")
	}
	return status, nil
}

func (c *Client) Register(
	ctx context.Context,
	userHash [8]byte,
	sessionID string,
) error {
	if sessionID == "" || len(sessionID) > maximumSessionIDBytes {
		return fmt.Errorf("client session ID must contain 1..%d bytes", maximumSessionIDBytes)
	}
	form := url.Values{
		"user_hash":         {hex.EncodeToString(userHash[:])},
		"client_session_id": {sessionID},
	}
	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		c.baseURL+"/v1/register",
		strings.NewReader(form.Encode()),
	)
	if err != nil {
		return fmt.Errorf("create node registration request: %w", err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	response, body, err := c.do(request)
	if err != nil {
		return err
	}
	if response.StatusCode != http.StatusCreated {
		return responseError(response.StatusCode, body)
	}
	var registered struct {
		SessionToken string `json:"session_token"`
	}
	if err := json.Unmarshal(body, &registered); err != nil {
		return fmt.Errorf("decode node registration: %w", err)
	}
	decodedToken, err := hex.DecodeString(registered.SessionToken)
	if err != nil || len(decodedToken) != 16 {
		return fmt.Errorf("node returned an invalid session token")
	}

	c.mutex.Lock()
	c.sessionToken = registered.SessionToken
	c.mutex.Unlock()
	return nil
}

// Send reports node acceptance only; it does not imply radio or recipient delivery.
func (c *Client) Send(ctx context.Context, packet []byte) error {
	if len(packet) < protocol.HeaderSize {
		return fmt.Errorf("packet is shorter than the %d-byte header", protocol.HeaderSize)
	}
	if len(packet) > protocol.MaxPacketSize {
		return fmt.Errorf("packet exceeds %d bytes", protocol.MaxPacketSize)
	}
	form := url.Values{"packet": {hex.EncodeToString(packet)}}
	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		c.baseURL+"/v1/send",
		strings.NewReader(form.Encode()),
	)
	if err != nil {
		return fmt.Errorf("create node send request: %w", err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if err := c.authorize(request); err != nil {
		return err
	}

	response, body, err := c.do(request)
	if err != nil {
		return err
	}
	if response.StatusCode != http.StatusAccepted {
		return responseError(response.StatusCode, body)
	}
	var accepted struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(body, &accepted); err != nil {
		return fmt.Errorf("decode node send response: %w", err)
	}
	if accepted.Status != "accepted_durable" {
		return fmt.Errorf("node did not confirm durable acceptance")
	}
	return nil
}

func (c *Client) Pull(ctx context.Context) ([][]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/v1/pull", nil)
	if err != nil {
		return nil, fmt.Errorf("create node pull request: %w", err)
	}
	if err := c.authorize(request); err != nil {
		return nil, err
	}
	response, body, err := c.do(request)
	if err != nil {
		return nil, err
	}
	if response.StatusCode == http.StatusNoContent {
		return nil, nil
	}
	if response.StatusCode != http.StatusOK {
		return nil, responseError(response.StatusCode, body)
	}

	var pulled struct {
		Packets []string `json:"packets"`
	}
	if err := json.Unmarshal(body, &pulled); err != nil {
		return nil, fmt.Errorf("decode pulled packets: %w", err)
	}
	packets := make([][]byte, 0, len(pulled.Packets))
	for _, encoded := range pulled.Packets {
		packet, err := hex.DecodeString(encoded)
		if err != nil || len(packet) < protocol.HeaderSize || len(packet) > protocol.MaxPacketSize {
			return nil, fmt.Errorf("node returned an invalid packet")
		}
		packets = append(packets, packet)
	}
	return packets, nil
}

func (c *Client) Outbox(ctx context.Context) ([]OutboxStatus, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/v1/outbox", nil)
	if err != nil {
		return nil, fmt.Errorf("create outbox request: %w", err)
	}
	if err := c.authorize(request); err != nil {
		return nil, err
	}
	response, body, err := c.do(request)
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusOK {
		return nil, responseError(response.StatusCode, body)
	}
	var decoded struct {
		Messages []OutboxStatus `json:"messages"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		return nil, fmt.Errorf("decode outbox response: %w", err)
	}
	if len(decoded.Messages) > 16 {
		return nil, fmt.Errorf("node returned too many outbox statuses")
	}
	for _, status := range decoded.Messages {
		messageID, err := hex.DecodeString(status.MessageID)
		if err != nil || len(messageID) != len(protocol.MessageID{}) || !validTransportState(status.State) {
			return nil, fmt.Errorf("node returned an invalid outbox status")
		}
	}
	return decoded.Messages, nil
}

func (c *Client) AcknowledgePulled(ctx context.Context, header protocol.Header) error {
	if header.SourceNode == 0 || header.MessageID.IsZero() ||
		(header.Type != protocol.PacketTypeData && header.Type != protocol.PacketTypeDeliveryAck) {
		return fmt.Errorf("invalid pulled packet header")
	}
	form := url.Values{
		"packet_type": {strconv.FormatUint(uint64(header.Type), 10)},
		"source_node": {strconv.FormatUint(uint64(header.SourceNode), 10)},
		"message_id":  {hex.EncodeToString(header.MessageID[:])},
	}
	return c.postAuthorizedNoContent(ctx, "/v1/pull/ack", form)
}

func (c *Client) ConfirmDelivery(ctx context.Context, messageID protocol.MessageID) error {
	if messageID.IsZero() {
		return fmt.Errorf("message ID cannot be empty")
	}
	form := url.Values{"message_id": {hex.EncodeToString(messageID[:])}}
	return c.postAuthorizedNoContent(ctx, "/v1/delivery/confirm", form)
}

// AcknowledgeOutbox removes an expired ciphertext only after its terminal
// state has been reconciled into the client's persistent history.
func (c *Client) AcknowledgeOutbox(ctx context.Context, messageID protocol.MessageID) error {
	if messageID.IsZero() {
		return fmt.Errorf("message ID cannot be empty")
	}
	form := url.Values{"message_id": {hex.EncodeToString(messageID[:])}}
	return c.postAuthorizedNoContent(ctx, "/v1/outbox/ack", form)
}

// DiscoveryPeer is one RAM-only nearby-pairing entry held by the local node.
type DiscoveryPeer struct {
	Kind       string `json:"kind"`
	SourceNode uint16 `json:"source_node"`
	UserHash   string `json:"user_hash"`
	PublicKey  string `json:"public_key"`
	Nonce      string `json:"nonce"`
	Label      string `json:"label"`
	RSSIDbmX10 int16  `json:"rssi_dbm_x10"`
}

type DiscoverySnapshot struct {
	PairingActive bool            `json:"pairing_active"`
	Peers         []DiscoveryPeer `json:"peers"`
}

// EnableDiscovery opens the node's 2-minute pairing window: it will accept
// inbound announces/accepts over LoRa and hold them in RAM only.
func (c *Client) EnableDiscovery(ctx context.Context) error {
	return c.postAuthorizedNoContent(ctx, "/v1/discovery/enable", url.Values{})
}

// DisableDiscovery closes the pairing window and clears pending peers.
func (c *Client) DisableDiscovery(ctx context.Context) error {
	return c.postAuthorizedNoContent(ctx, "/v1/discovery/disable", url.Values{})
}

// DiscoveryPeers returns the node's current pairing snapshot. Announce peers
// are visible to any registered client; accept peers only to the addressed
// client, matching firmware filtering.
func (c *Client) DiscoveryPeers(ctx context.Context) (DiscoverySnapshot, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/v1/discovery", nil)
	if err != nil {
		return DiscoverySnapshot{}, fmt.Errorf("create discovery request: %w", err)
	}
	if err := c.authorize(request); err != nil {
		return DiscoverySnapshot{}, err
	}
	response, body, err := c.do(request)
	if err != nil {
		return DiscoverySnapshot{}, err
	}
	if response.StatusCode != http.StatusOK {
		return DiscoverySnapshot{}, responseError(response.StatusCode, body)
	}
	var snapshot DiscoverySnapshot
	if err := json.Unmarshal(body, &snapshot); err != nil {
		return DiscoverySnapshot{}, fmt.Errorf("decode discovery snapshot: %w", err)
	}
	if len(snapshot.Peers) > 4 {
		return DiscoverySnapshot{}, fmt.Errorf("node returned too many discovery peers")
	}
	for _, peer := range snapshot.Peers {
		if peer.SourceNode == 0 ||
			(peer.Kind != "announce" && peer.Kind != "accept") ||
			!validHexLength(peer.UserHash, 8) ||
			!validHexLength(peer.PublicKey, 32) ||
			!validHexLength(peer.Nonce, 16) {
			return DiscoverySnapshot{}, fmt.Errorf("node returned an invalid discovery peer")
		}
	}
	return snapshot, nil
}

func validHexLength(encoded string, byteCount int) bool {
	decoded, err := hex.DecodeString(encoded)
	return err == nil && len(decoded) == byteCount
}

// SubmitDiscoveryAnnounce queues a broadcast CONTACT_ANNOUNCE packet on the
// local node for bounded-repeat LoRa transmission during pairing.
func (c *Client) SubmitDiscoveryAnnounce(ctx context.Context, packet []byte) error {
	return c.submitDiscoveryPacket(ctx, "/v1/discovery/announce", packet)
}

// SubmitDiscoveryAccept queues a unicast CONTACT_ACCEPT packet on the local
// node for bounded-repeat LoRa transmission during pairing.
func (c *Client) SubmitDiscoveryAccept(ctx context.Context, packet []byte) error {
	return c.submitDiscoveryPacket(ctx, "/v1/discovery/respond", packet)
}

func (c *Client) submitDiscoveryPacket(ctx context.Context, path string, packet []byte) error {
	if len(packet) < protocol.HeaderSize || len(packet) > protocol.MaxPacketSize {
		return fmt.Errorf("discovery packet length %d out of range", len(packet))
	}
	form := url.Values{"packet": {hex.EncodeToString(packet)}}
	request, err := http.NewRequestWithContext(
		ctx, http.MethodPost, c.baseURL+path, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("create discovery request: %w", err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if err := c.authorize(request); err != nil {
		return err
	}
	response, body, err := c.do(request)
	if err != nil {
		return err
	}
	if response.StatusCode != http.StatusAccepted {
		return responseError(response.StatusCode, body)
	}
	return nil
}

func (c *Client) postAuthorizedNoContent(ctx context.Context, path string, form url.Values) error {
	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		c.baseURL+path,
		strings.NewReader(form.Encode()),
	)
	if err != nil {
		return fmt.Errorf("create node request: %w", err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if err := c.authorize(request); err != nil {
		return err
	}
	response, body, err := c.do(request)
	if err != nil {
		return err
	}
	if response.StatusCode != http.StatusNoContent {
		return responseError(response.StatusCode, body)
	}
	return nil
}

func validTransportState(state TransportState) bool {
	switch state {
	case TransportQueued, TransportTransmitting, TransportWaitingAck, TransportExpired:
		return true
	default:
		return false
	}
}

func (c *Client) authorize(request *http.Request) error {
	c.mutex.RLock()
	token := c.sessionToken
	c.mutex.RUnlock()
	if token == "" {
		return ErrNotRegistered
	}
	request.Header.Set("Authorization", "Bearer "+token)
	return nil
}

func (c *Client) do(request *http.Request) (*http.Response, []byte, error) {
	response, err := c.httpClient.Do(request)
	if err != nil {
		return nil, nil, fmt.Errorf("contact node: %w", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, maximumResponseBytes+1))
	if err != nil {
		return nil, nil, fmt.Errorf("read node response: %w", err)
	}
	if len(body) > maximumResponseBytes {
		return nil, nil, fmt.Errorf("node response exceeds %d bytes", maximumResponseBytes)
	}
	return response, body, nil
}

func responseError(statusCode int, body []byte) error {
	var response struct {
		Status string `json:"status"`
	}
	_ = json.Unmarshal(body, &response)
	return &Error{StatusCode: statusCode, Status: response.Status}
}
