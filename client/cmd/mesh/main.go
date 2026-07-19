package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	tea "charm.land/bubbletea/v2"

	"github.com/Hemantabhusal/mesh_code/client/internal/app"
	"github.com/Hemantabhusal/mesh_code/client/internal/contact"
	"github.com/Hemantabhusal/mesh_code/client/internal/profile"
	"github.com/Hemantabhusal/mesh_code/client/internal/security"
)

type clientRunner func(security.UserHash, []contact.Card) error

func main() {
	configDirectory, err := os.UserConfigDir()
	if err != nil {
		exitWithError("locate user configuration directory", err)
	}

	if err := run(os.Args[1:], os.Stdout, filepath.Join(configDirectory, "mesh-client"), runClient); err != nil {
		exitWithError("run command", err)
	}
}

func run(args []string, output io.Writer, profileDirectory string, launch clientRunner) error {
	identityStore := profile.NewStore(profileDirectory)
	contactStore := contact.NewStore(profileDirectory)

	if len(args) == 0 {
		identity, err := identityStore.LoadOrCreate()
		if err != nil {
			return fmt.Errorf("load client identity: %w", err)
		}
		contacts, err := contactStore.List()
		if err != nil {
			return err
		}
		if launch == nil {
			return fmt.Errorf("client runner is unavailable")
		}
		return launch(identity.UserHash(), contacts)
	}

	if len(args) >= 2 && args[0] == "qr" && args[1] == "generate" {
		if len(args) > 3 {
			return qrUsageError()
		}
		identity, err := identityStore.LoadOrCreate()
		if err != nil {
			return fmt.Errorf("load client identity: %w", err)
		}
		outputPath := fmt.Sprintf("mesh-contact-%x.png", identity.UserHash())
		if len(args) == 3 {
			outputPath = args[2]
		}
		if err := contact.WriteQRImage(outputPath, contact.NewCard(identity)); err != nil {
			return err
		}
		fmt.Fprintf(output, "Contact QR image created: %s\n", outputPath)
		return nil
	}

	if len(args) == 3 && args[0] == "qr" && args[1] == "import" {
		card, err := contact.ReadQRImage(args[2])
		if err != nil {
			return err
		}
		if err := contactStore.Save(card); err != nil {
			return err
		}
		fmt.Fprintf(output, "Contact imported: %s\n", card.UserHash)
		return nil
	}

	return qrUsageError()
}

func runClient(localHash security.UserHash, contacts []contact.Card) error {
	program := tea.NewProgram(app.NewModel(localHash, contacts))
	if _, err := program.Run(); err != nil {
		return fmt.Errorf("run client: %w", err)
	}
	return nil
}

func qrUsageError() error {
	return fmt.Errorf("usage: mesh qr generate [output.png] | mesh qr import <image.png>")
}

func exitWithError(operation string, err error) {
	fmt.Fprintf(os.Stderr, "mesh-client: %s: %v\n", operation, err)
	os.Exit(1)
}
