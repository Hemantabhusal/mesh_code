package main

import (
	"fmt"
	"os"
	"path/filepath"

	tea "charm.land/bubbletea/v2"

	"github.com/Hemantabhusal/mesh_code/client/internal/app"
	"github.com/Hemantabhusal/mesh_code/client/internal/profile"
)

func main() {
	configDirectory, err := os.UserConfigDir()
	if err != nil {
		exitWithError("locate user configuration directory", err)
	}

	identity, err := profile.NewStore(filepath.Join(configDirectory, "mesh-client")).LoadOrCreate()
	if err != nil {
		exitWithError("load client identity", err)
	}

	program := tea.NewProgram(app.NewModel(identity.UserHash()))
	if _, err := program.Run(); err != nil {
		exitWithError("run client", err)
	}
}

func exitWithError(operation string, err error) {
	fmt.Fprintf(os.Stderr, "mesh-client: %s: %v\n", operation, err)
	os.Exit(1)
}
