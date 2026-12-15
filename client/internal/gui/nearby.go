package gui

import (
	"context"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/Hemantabhusal/mesh_code/client/internal/discovery"
	"github.com/Hemantabhusal/mesh_code/client/internal/nodeapi"
	"github.com/Hemantabhusal/mesh_code/client/internal/protocol"
)

const (
	nearbyWindowDuration = 2 * time.Minute
	nearbyPollInterval   = time.Second
	nearbyRequestTimeout = 5 * time.Second
)

// DiscoveryNode is the optional node capability used by Nearby pairing.
// Older firmware without discovery endpoints keeps working for messaging;
// pairing reports that a firmware update is required.
type DiscoveryNode interface {
	EnableDiscovery(ctx context.Context) error
	DisableDiscovery(ctx context.Context) error
	DiscoveryPeers(ctx context.Context) (nodeapi.DiscoverySnapshot, error)
	SubmitDiscoveryAnnounce(ctx context.Context, packet []byte) error
	SubmitDiscoveryAccept(ctx context.Context, packet []byte) error
}

func (w *Window) discoveryNode() (DiscoveryNode, bool) {
	if w.node == nil {
		return nil, false
	}
	node, ok := w.node.(DiscoveryNode)
	return node, ok
}

func (w *Window) nearbyLabel() string {
	return filepath.Base(filepath.Clean(w.profileDirectory))
}

func (w *Window) toggleNearby() {
	if w.nearbyActive {
		w.stopNearbyFromUI("Nearby pairing stopped.")
		return
	}
	if w.connectedNodeID == 0 {
		w.status.SetText("Connect to a node before using Nearby pairing.")
		return
	}
	node, ok := w.discoveryNode()
	if !ok {
		w.status.SetText("Nearby pairing needs updated node firmware (0.6.0-dev or later).")
		return
	}
	nonce, err := discovery.NewNonce()
	if err != nil {
		w.status.SetText("Nearby pairing failed: " + err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), nearbyWindowDuration)
	w.nearbyActive = true
	w.nearbyCancel = cancel
	w.nearbyNonce = nonce
	w.nearbyPrompted = make(map[string]bool)
	if w.nearbyButton != nil {
		w.nearbyButton.SetText("Stop Nearby")
	}
	w.status.SetText("Nearby pairing on for 2 minutes. Ask the other person to enable Nearby too.")
	go w.runNearby(ctx, node, w.connectedNodeID, w.nearbyLabel(), nonce)
}

// StopNearby cancels an active pairing window and tells the node to clear it.
// It is safe to call when pairing is inactive.
func (w *Window) StopNearby() {
	if w.nearbyCancel != nil {
		w.nearbyCancel()
		w.nearbyCancel = nil
	}
	if !w.nearbyActive {
		return
	}
	w.nearbyActive = false
	if w.nearbyButton != nil {
		w.nearbyButton.SetText("Nearby")
	}
	if node, ok := w.discoveryNode(); ok {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), nearbyRequestTimeout)
			defer cancel()
			_ = node.DisableDiscovery(ctx)
		}()
	}
}

func (w *Window) stopNearbyFromUI(message string) {
	if !w.nearbyActive {
		return
	}
	cancel := w.nearbyCancel
	w.nearbyCancel = nil
	w.nearbyActive = false
	if cancel != nil {
		cancel()
	}
	if w.nearbyButton != nil {
		w.nearbyButton.SetText("Nearby")
	}
	w.status.SetText(message)
	if node, ok := w.discoveryNode(); ok {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), nearbyRequestTimeout)
			defer cancel()
			_ = node.DisableDiscovery(ctx)
		}()
	}
}

func (w *Window) failNearbyFromUI(err error) {
	if !w.nearbyActive {
		return
	}
	cancel := w.nearbyCancel
	w.nearbyCancel = nil
	w.nearbyActive = false
	if cancel != nil {
		cancel()
	}
	if w.nearbyButton != nil {
		w.nearbyButton.SetText("Nearby")
	}
	w.status.SetText("Nearby pairing failed: " + err.Error())
}

func (w *Window) runNearby(
	ctx context.Context,
	node DiscoveryNode,
	sourceNode uint16,
	label string,
	nonce [16]byte,
) {
	requestCtx, cancel := context.WithTimeout(ctx, nearbyRequestTimeout)
	err := node.EnableDiscovery(requestCtx)
	cancel()
	if err != nil {
		fyne.Do(func() { w.failNearbyFromUI(err) })
		return
	}
	announce, err := discovery.BuildAnnounce(sourceNode, w.identity, label, nonce)
	if err != nil {
		fyne.Do(func() { w.failNearbyFromUI(err) })
		return
	}
	requestCtx, cancel = context.WithTimeout(ctx, nearbyRequestTimeout)
	err = node.SubmitDiscoveryAnnounce(requestCtx, announce)
	cancel()
	if err != nil {
		fyne.Do(func() { w.failNearbyFromUI(err) })
		return
	}

	ticker := time.NewTicker(nearbyPollInterval)
	defer ticker.Stop()
	lastPollError := ""
	for {
		select {
		case <-ctx.Done():
			fyne.Do(func() {
				if w.nearbyActive {
					w.nearbyCancel = nil
					w.nearbyActive = false
					if w.nearbyButton != nil {
						w.nearbyButton.SetText("Nearby")
					}
					w.status.SetText("Nearby pairing timed out. No new contact was added unless you confirmed one.")
					go func() {
						disableCtx, disableCancel := context.WithTimeout(context.Background(), nearbyRequestTimeout)
						defer disableCancel()
						_ = node.DisableDiscovery(disableCtx)
					}()
				}
			})
			return
		case <-ticker.C:
		}
		requestCtx, cancel := context.WithTimeout(ctx, nearbyRequestTimeout)
		snapshot, err := node.DiscoveryPeers(requestCtx)
		cancel()
		if err != nil {
			message := err.Error()
			if message != lastPollError {
				lastPollError = message
				fyne.Do(func() {
					if w.nearbyActive {
						w.status.SetText("Nearby pairing: " + message)
					}
				})
			}
			continue
		}
		lastPollError = ""
		fyne.Do(func() { w.handleNearbySnapshot(snapshot) })
	}
}

func peerAnnouncement(peer nodeapi.DiscoveryPeer) (discovery.Announcement, error) {
	var announcement discovery.Announcement
	switch peer.Kind {
	case "announce":
		announcement.Kind = protocol.PacketTypeContactAnnounce
		announcement.DestinationNode = protocol.BroadcastNodeID
	case "accept":
		announcement.Kind = protocol.PacketTypeContactAccept
	default:
		return discovery.Announcement{}, fmt.Errorf("unknown discovery peer kind %q", peer.Kind)
	}
	announcement.SourceNode = peer.SourceNode
	announcement.Label = peer.Label
	publicKey, err := hex.DecodeString(peer.PublicKey)
	if err != nil || len(publicKey) != 32 {
		return announcement, fmt.Errorf("invalid nearby public key")
	}
	copy(announcement.PublicKey[:], publicKey)
	hash, err := hex.DecodeString(peer.UserHash)
	if err != nil || len(hash) != 8 {
		return announcement, fmt.Errorf("invalid nearby user hash")
	}
	copy(announcement.UserHash[:], hash)
	copy(announcement.SenderHash[:], hash)
	nonce, err := hex.DecodeString(peer.Nonce)
	if err != nil || len(nonce) != 16 {
		return announcement, fmt.Errorf("invalid nearby nonce")
	}
	copy(announcement.Nonce[:], nonce)
	return announcement, nil
}

func (w *Window) alreadyContact(userHash string) bool {
	for _, saved := range w.contacts {
		if saved.Card.UserHash == userHash {
			return true
		}
	}
	return false
}

// handleNearbySnapshot runs on the UI thread. Accept entries take priority
// over announce entries from the same user so a user who both broadcast and
// accepted is prompted only once, with the stronger accept flow.
func (w *Window) handleNearbySnapshot(snapshot nodeapi.DiscoverySnapshot) {
	if !w.nearbyActive {
		return
	}
	var accepts []discovery.Announcement
	var announces []discovery.Announcement
	acceptedHashes := make(map[string]bool)
	for _, peer := range snapshot.Peers {
		announcement, err := peerAnnouncement(peer)
		if err != nil {
			continue
		}
		// Announcements about ourselves (same node echo) are not a peer.
		ownHash := w.identity.UserHash()
		if announcement.SourceNode == w.connectedNodeID &&
			hex.EncodeToString(announcement.UserHash[:]) == hex.EncodeToString(ownHash[:]) {
			continue
		}
		if announcement.Kind == protocol.PacketTypeContactAccept {
			accepts = append(accepts, announcement)
			acceptedHashes[hex.EncodeToString(announcement.UserHash[:])] = true
		} else {
			announces = append(announces, announcement)
		}
	}
	if w.nearbyPrompted == nil {
		w.nearbyPrompted = make(map[string]bool)
	}
	for _, announcement := range accepts {
		hash := hex.EncodeToString(announcement.UserHash[:])
		key := "accept:" + hash
		if w.nearbyPrompted[key] || w.alreadyContact(hash) {
			continue
		}
		w.nearbyPrompted[key] = true
		w.nearbyPrompted["announce:"+hash] = true
		w.showPairingCodeDialog(announcement, "accepted your pairing request")
		return
	}
	for _, announcement := range announces {
		hash := hex.EncodeToString(announcement.UserHash[:])
		key := "announce:" + hash
		if acceptedHashes[hash] {
			w.nearbyPrompted[key] = true
			continue
		}
		if w.nearbyPrompted[key] || w.alreadyContact(hash) {
			continue
		}
		w.nearbyPrompted[key] = true
		w.showAnnounceDialog(announcement)
		return
	}
}

func (w *Window) showAnnounceDialog(announcement discovery.Announcement) {
	name := announcement.Label
	if name == "" {
		name = "Nearby user"
	}
	text := fmt.Sprintf(
		"%s (via node %d) wants to exchange contact keys over LoRa.\n\nContact ID %x\n\nAccepting sends your public key back. Only accept people you expect.",
		name, announcement.SourceNode, announcement.UserHash[:],
	)
	dialog.NewConfirm("Nearby pairing request", text, func(accepted bool) {
		if !accepted {
			w.status.SetText("Nearby pairing request rejected.")
			return
		}
		w.sendPairingAccept(announcement)
	}, w.window).Show()
}

func (w *Window) sendPairingAccept(announcement discovery.Announcement) {
	node, ok := w.discoveryNode()
	if !ok {
		w.status.SetText("Nearby pairing needs updated node firmware (0.6.0-dev or later).")
		return
	}
	packet, err := discovery.BuildAccept(
		w.connectedNodeID, announcement.SourceNode, w.identity,
		announcement.UserHash, w.nearbyLabel(), w.nearbyNonce,
	)
	if err != nil {
		w.status.SetText("Nearby pairing failed: " + err.Error())
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), nearbyRequestTimeout)
		defer cancel()
		err := node.SubmitDiscoveryAccept(ctx, packet)
		fyne.Do(func() {
			if err != nil {
				w.status.SetText("Nearby pairing accept failed: " + err.Error())
				return
			}
			w.showPairingCodeDialog(announcement, "You accepted this pairing request")
		})
	}()
}

func (w *Window) showPairingCodeDialog(announcement discovery.Announcement, intro string) {
	card, err := announcement.Card()
	if err != nil {
		w.status.SetText("Nearby pairing failed: " + err.Error())
		return
	}
	var ownPublicKey [32]byte
	copy(ownPublicKey[:], w.identity.PublicKeyBytes())
	code := discovery.VerificationCode(ownPublicKey, announcement.PublicKey, w.nearbyNonce, announcement.Nonce)

	nameEntry := widget.NewEntry()
	if announcement.Label != "" {
		nameEntry.SetText(announcement.Label)
	} else {
		nameEntry.SetText("Nearby contact")
	}
	peerName := announcement.Label
	if peerName == "" {
		peerName = "Nearby user"
	}
	codeLabel := widget.NewLabelWithStyle(code, fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	content := container.NewVBox(
		widget.NewLabel(fmt.Sprintf("%s (%s) — compare this code with them before confirming.", intro, peerName)),
		codeLabel,
		widget.NewLabel(fmt.Sprintf("Contact ID %x", announcement.UserHash[:])),
	)
	form := dialog.NewForm(
		"Verify pairing code",
		"Confirm & Save",
		"Cancel",
		[]*widget.FormItem{
			widget.NewFormItem("Code", content),
			widget.NewFormItem("Name", nameEntry),
		},
		func(confirmed bool) {
			if !confirmed {
				w.status.SetText("Nearby pairing cancelled. The contact was not saved.")
				return
			}
			imported, err := w.service.AddContactCard(card, nameEntry.Text)
			if err != nil {
				w.showError(err)
				return
			}
			if err := w.reloadContacts(imported.Card.UserHash); err != nil {
				w.showError(err)
				return
			}
			w.stopNearbyFromUI(fmt.Sprintf("%s was added by Nearby pairing.", imported.Name))
		},
		w.window,
	)
	form.Resize(fyne.NewSize(460, 300))
	form.Show()
}
