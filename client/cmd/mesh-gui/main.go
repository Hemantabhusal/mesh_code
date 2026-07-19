package main

import (
	"fmt"
	"os"
	"path/filepath"

	"fyne.io/fyne/v2/app"

	"github.com/Hemantabhusal/mesh_code/client/internal/chat"
	"github.com/Hemantabhusal/mesh_code/client/internal/contact"
	"github.com/Hemantabhusal/mesh_code/client/internal/gui"
	"github.com/Hemantabhusal/mesh_code/client/internal/history"
	"github.com/Hemantabhusal/mesh_code/client/internal/profile"
	"github.com/Hemantabhusal/mesh_code/client/internal/security"
)

type localClient struct {
	identity *security.Identity
	history  *history.Store
	service  *chat.Service
}

func main() {
	configDirectory, err := os.UserConfigDir()
	if err != nil {
		exitWithError("locate user configuration directory", err)
	}
	profileDirectory := filepath.Join(configDirectory, "mesh-client")
	client, err := openClient(profileDirectory)
	if err != nil {
		exitWithError("open local client", err)
	}
	defer client.Close()

	application := app.NewWithID("np.edu.ioe.mesh-client")
	window := application.NewWindow("Mesh")
	if _, err := gui.NewWindow(window, client.identity, client.service, profileDirectory); err != nil {
		exitWithError("create desktop window", err)
	}
	window.ShowAndRun()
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
