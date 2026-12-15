package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"fyne.io/fyne/v2/app"

	"github.com/Hemantabhusal/mesh_code/client/internal/chat"
	"github.com/Hemantabhusal/mesh_code/client/internal/contact"
	"github.com/Hemantabhusal/mesh_code/client/internal/gui"
	"github.com/Hemantabhusal/mesh_code/client/internal/history"
	"github.com/Hemantabhusal/mesh_code/client/internal/nodeapi"
	"github.com/Hemantabhusal/mesh_code/client/internal/profile"
	"github.com/Hemantabhusal/mesh_code/client/internal/security"
)

const (
	nodeURLEnvironment          = "MESH_NODE_URL"
	directPeerNodeEnvironment   = "MESH_DIRECT_PEER_NODE_ID"
	profileDirectoryEnvironment = "MESH_PROFILE_DIR"
	defaultNodeURL              = "http://192.168.4.1"
)

type localClient struct {
	identity *security.Identity
	history  *history.Store
	service  *chat.Service
}

func main() {
	profileDirectory, err := configuredProfileDirectory()
	if err != nil {
		exitWithError("configure client profile", err)
	}
	client, err := openClient(profileDirectory)
	if err != nil {
		exitWithError("open local client", err)
	}
	defer client.Close()

	application := app.NewWithID("np.edu.ioe.mesh-client")
	window := application.NewWindow("Mesh")
	nodeClient, err := nodeapi.New(configuredNodeURL(), nil)
	if err != nil {
		exitWithError("configure local node", err)
	}
	clientSessionID, err := newClientSessionID()
	if err != nil {
		exitWithError("create client session", err)
	}
	peerNodeID, err := configuredPeerNodeID()
	if err != nil {
		exitWithError("configure direct peer node", err)
	}
	var direct gui.DirectMessenger
	if peerNodeID != 0 {
		direct = chat.NewDirectService(
			client.identity,
			contact.NewStore(profileDirectory),
			client.history,
			nodeClient,
			peerNodeID,
		)
	}
	view, err := gui.NewWindow(
		window,
		client.identity,
		client.service,
		profileDirectory,
		nodeClient,
		clientSessionID,
		direct,
	)
	if err != nil {
		exitWithError("create desktop window", err)
	}
	view.StartAutomaticSync()
	defer view.StopAutomaticSync()
	defer view.StopNearby()
	window.ShowAndRun()
}

func configuredProfileDirectory() (string, error) {
	configured := strings.TrimSpace(os.Getenv(profileDirectoryEnvironment))
	if configured != "" {
		configured = filepath.Clean(configured)
		if !filepath.IsAbs(configured) {
			return "", fmt.Errorf("%s must be an absolute path", profileDirectoryEnvironment)
		}
		return configured, nil
	}

	configDirectory, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("locate user configuration directory: %w", err)
	}
	return filepath.Join(configDirectory, "mesh-client"), nil
}

func configuredPeerNodeID() (uint16, error) {
	configured := strings.TrimSpace(os.Getenv(directPeerNodeEnvironment))
	if configured == "" {
		return 0, nil
	}
	parsed, err := strconv.ParseUint(configured, 10, 16)
	if err != nil || parsed == 0 || parsed == uint64(^uint16(0)) {
		return 0, fmt.Errorf("%s must be a node ID from 1 to 65534", directPeerNodeEnvironment)
	}
	return uint16(parsed), nil
}

func configuredNodeURL() string {
	configured := strings.TrimSpace(os.Getenv(nodeURLEnvironment))
	if configured == "" {
		return defaultNodeURL
	}
	return configured
}

func newClientSessionID() (string, error) {
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return "", fmt.Errorf("generate random session ID: %w", err)
	}
	return hex.EncodeToString(random), nil
}

func openClient(profileDirectory string) (*localClient, error) {
	identity, err := profile.NewStore(profileDirectory).LoadOrCreate()
	if err != nil {
		return nil, err
	}
	historyStore, err := history.Open(profileDirectory)
	if err != nil {
		return nil, err
	}
	service := chat.NewService(contact.NewStore(profileDirectory), historyStore)
	return &localClient{identity: identity, history: historyStore, service: service}, nil
}

func (c *localClient) Close() error {
	if c == nil {
		return nil
	}
	return c.history.Close()
}

func exitWithError(operation string, err error) {
	fmt.Fprintf(os.Stderr, "mesh-client: %s: %v\n", operation, err)
	os.Exit(1)
}
