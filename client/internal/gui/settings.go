package gui

import (
	"fmt"
	"image/color"
	"net/url"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
)

const (
	NodeURLPreferenceKey    = "node.url"
	PeerNodeIDPreferenceKey = "node.peer_id"
	OwnNodeIDPreferenceKey  = "node.own_id"
	DefaultNodeURL          = "http://192.168.4.1"
)

// NodeConfigApplier rebuilds the node connector and direct messenger when the
// user updates Node URL or Peer Node ID from the in-app Settings dialog.
type NodeConfigApplier func(nodeURL string, peerNodeID uint16) (NodeConnector, DirectMessenger, error)

func ValidateNodeURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	parsed, err := url.ParseRequestURI(trimmed)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "", fmt.Errorf("invalid node URL %q", raw)
	}
	return strings.TrimRight(parsed.String(), "/"), nil
}

func ParsePeerNodeID(raw string) (uint16, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, nil
	}
	parsed, err := strconv.ParseUint(trimmed, 10, 16)
	if err != nil || parsed == 0 || parsed == uint64(^uint16(0)) {
		return 0, fmt.Errorf("peer node ID must be from 1 to 65534")
	}
	return uint16(parsed), nil
}

func (w *Window) ConfigureNodeSettings(
	currentNodeURL string,
	currentPeerNodeID uint16,
	applier NodeConfigApplier,
) {
	if w == nil {
		return
	}
	if strings.TrimSpace(currentNodeURL) == "" {
		currentNodeURL = DefaultNodeURL
	}
	w.nodeURL = currentNodeURL
	w.peerNodeID = currentPeerNodeID
	w.applyNodeConfig = applier
}

func (w *Window) openNodeSettings() {
	urlEntry := widget.NewEntry()
	if w.nodeURL != "" {
		urlEntry.SetText(w.nodeURL)
	} else {
		urlEntry.SetText(DefaultNodeURL)
	}
	urlEntry.SetPlaceHolder(DefaultNodeURL)

	peerEntry := widget.NewEntry()
	if w.peerNodeID != 0 {
		peerEntry.SetText(strconv.FormatUint(uint64(w.peerNodeID), 10))
	}
	peerEntry.SetPlaceHolder("1..65534 (e.g. 4)")

	form := dialog.NewForm(
		"Node Settings",
		"Save",
		"Cancel",
		[]*widget.FormItem{
			widget.NewFormItem("Node URL", urlEntry),
			widget.NewFormItem("Peer Node ID (fallback)", peerEntry),
		},
		func(confirmed bool) {
			if !confirmed {
				return
			}
			if err := w.applyNodeSettings(urlEntry.Text, peerEntry.Text); err != nil {
				w.showError(err)
			}
		},
		w.window,
	)
	if !w.isMobile {
		form.Resize(fyne.NewSize(420, 220))
	}
	form.Show()
}

func (w *Window) applyNodeSettings(rawURL, rawPeerID string) error {
	cleanURL, err := ValidateNodeURL(rawURL)
	if err != nil {
		return err
	}
	peerID, err := ParsePeerNodeID(rawPeerID)
	if err != nil {
		return err
	}

	if w.applyNodeConfig != nil {
		node, direct, err := w.applyNodeConfig(cleanURL, peerID)
		if err != nil {
			return err
		}
		w.node = node
		w.direct = direct
	}

	w.nodeURL = cleanURL
	w.peerNodeID = peerID
	if w.application != nil {
		w.application.Preferences().SetString(NodeURLPreferenceKey, cleanURL)
		w.application.Preferences().SetInt(PeerNodeIDPreferenceKey, int(peerID))
	}

	w.connectedNodeID = 0
	w.automaticSyncRetryAfter = time.Time{}
	w.automaticSyncStatus = ""
	if w.checkButton != nil {
		w.checkButton.Disable()
	}
	if w.connectionDot != nil {
		w.connectionDot.FillColor = color.NRGBA{R: 170, G: 74, B: 74, A: 255}
		w.connectionDot.Refresh()
	}
	if w.connectionStatus != nil {
		w.connectionStatus.SetText("Node offline")
	}
	if w.status != nil {
		w.status.SetText("Node settings saved. Connecting...")
	}
	w.startNodeConnection(true)
	return nil
}
