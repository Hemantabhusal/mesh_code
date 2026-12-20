package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"

	"github.com/Hemantabhusal/mesh_code/client/internal/chat"
	"github.com/Hemantabhusal/mesh_code/client/internal/contact"
	"github.com/Hemantabhusal/mesh_code/client/internal/gui"
	"github.com/Hemantabhusal/mesh_code/client/internal/history"
	"github.com/Hemantabhusal/mesh_code/client/internal/metrics"
	"github.com/Hemantabhusal/mesh_code/client/internal/nodeapi"
	"github.com/Hemantabhusal/mesh_code/client/internal/profile"
	"github.com/Hemantabhusal/mesh_code/client/internal/security"
)

const (
	nodeURLEnvironment          = "MESH_NODE_URL"
	directPeerNodeEnvironment   = "MESH_DIRECT_PEER_NODE_ID"
	profileDirectoryEnvironment = "MESH_PROFILE_DIR"
	defaultNodeURL              = gui.DefaultNodeURL
)

type localClient struct {
	identity *security.Identity
	history  *history.Store
	service  *chat.Service
}

func main() {
	application := app.NewWithID("np.edu.ioe.meshclient")
	profileDirectory, err := resolveProfileDirectory(application)
	if err != nil {
		exitWithError("configure client profile", err)
	}
	client, err := openClient(profileDirectory)
	if err != nil {
		exitWithError("open local client", err)
	}
	defer client.Close()

	window := application.NewWindow("Mesh")
	nodeURL := resolveNodeURL(application.Preferences())
	peerNodeID, err := resolvePeerNodeID(application.Preferences())
	if err != nil {
		exitWithError("configure direct peer node", err)
	}
	nodeClient, direct, err := buildNodeEndpoints(client, profileDirectory, nodeURL, peerNodeID)
	if err != nil {
		exitWithError("configure local node", err)
	}
	clientSessionID, err := newClientSessionID()
	if err != nil {
		exitWithError("create client session", err)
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
	view.ConfigureNodeSettings(
		nodeURL,
		peerNodeID,
		func(updatedURL string, updatedPeerNodeID uint16) (gui.NodeConnector, gui.DirectMessenger, error) {
			return buildNodeEndpoints(client, profileDirectory, updatedURL, updatedPeerNodeID)
		},
	)
	view.StartAutomaticSync()
	defer view.StopAutomaticSync()
	defer view.StopNearby()
	window.ShowAndRun()
}

func buildNodeEndpoints(
	client *localClient,
	profileDirectory string,
	nodeURL string,
	peerNodeID uint16,
) (gui.NodeConnector, gui.DirectMessenger, error) {
	nodeClient, err := nodeapi.New(nodeURL, nil)
	if err != nil {
		return nil, nil, err
	}
	// Direct messaging is always available: the destination node is
	// resolved per contact from its learned locator, with peerNodeID
	// (env/settings, possibly 0) kept only as a fallback.
	direct := chat.NewDirectService(
		client.identity,
		contact.NewStore(profileDirectory),
		client.history,
		nodeClient,
		peerNodeID,
	)
	direct.SetMetricsLogger(metrics.NewLogger(profileDirectory))
	return nodeClient, direct, nil
}

func resolveProfileDirectory(application fyne.App) (string, error) {
	storageRoot := ""
	if application != nil && application.Storage() != nil {
		if rootURI := application.Storage().RootURI(); rootURI != nil {
			storageRoot = rootURI.Path()
		}
	}
	return resolveProfileDirectoryForDevice(storageRoot, fyne.CurrentDevice().IsMobile())
}

func resolveProfileDirectoryForDevice(storageRoot string, isMobile bool) (string, error) {
	if strings.TrimSpace(os.Getenv(profileDirectoryEnvironment)) != "" {
		return configuredProfileDirectory()
	}
	if isMobile && strings.TrimSpace(storageRoot) != "" {
		return filepath.Join(filepath.Clean(storageRoot), "profile"), nil
	}
	return configuredProfileDirectory()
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

func resolvePeerNodeID(preferences fyne.Preferences) (uint16, error) {
	if strings.TrimSpace(os.Getenv(directPeerNodeEnvironment)) != "" {
		return configuredPeerNodeID()
	}
	if preferences != nil {
		saved := preferences.Int(gui.PeerNodeIDPreferenceKey)
		if saved > 0 && saved < int(^uint16(0)) {
			return uint16(saved), nil
		}
	}
	return 0, nil
}

func configuredPeerNodeID() (uint16, error) {
	configured := strings.TrimSpace(os.Getenv(directPeerNodeEnvironment))
	if configured == "" {
		return 0, nil
	}
	peerID, err := gui.ParsePeerNodeID(configured)
	if err != nil {
		return 0, fmt.Errorf("%s must be a node ID from 1 to 65534", directPeerNodeEnvironment)
	}
	return peerID, nil
}

func resolveNodeURL(preferences fyne.Preferences) string {
	if strings.TrimSpace(os.Getenv(nodeURLEnvironment)) != "" {
		return configuredNodeURL()
	}
	if preferences != nil {
		if saved := strings.TrimSpace(preferences.String(gui.NodeURLPreferenceKey)); saved != "" {
			if clean, err := gui.ValidateNodeURL(saved); err == nil {
				return clean
			}
		}
	}
	return defaultNodeURL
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
