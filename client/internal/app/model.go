package app

import (
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Hemantabhusal/mesh_code/client/internal/contact"
	"github.com/Hemantabhusal/mesh_code/client/internal/message"
	"github.com/Hemantabhusal/mesh_code/client/internal/security"
)

const maxMessageBytes = 100

type inputFocus uint8

const (
	focusRecipient inputFocus = iota
	focusMessage
)

type queuedMessage struct {
	Recipient security.UserHash
	Message   *message.Outbound
}

type Model struct {
	localHash      security.UserHash
	contacts       []contact.Card
	recipientInput textinput.Model
	messageInput   textinput.Model
	focus          inputFocus
	queue          []queuedMessage
	status         string
	width          int
}

func NewModel(localHash security.UserHash, contacts []contact.Card) Model {
	recipientInput := textinput.New()
	recipientInput.Prompt = ""
	recipientInput.Placeholder = "Saved contact number or recipient hash"
	recipientInput.CharLimit = security.UserHashSize * 2
	recipientInput.SetWidth(40)
	recipientInput.SetVirtualCursor(true)
	recipientInput.Focus()

	messageInput := textinput.New()
	messageInput.Prompt = ""
	messageInput.Placeholder = "Short text message"
	messageInput.CharLimit = maxMessageBytes
	messageInput.SetWidth(64)
	messageInput.SetVirtualCursor(true)

	return Model{
		localHash:      localHash,
		contacts:       append([]contact.Card(nil), contacts...),
		recipientInput: recipientInput,
		messageInput:   messageInput,
		focus:          focusRecipient,
		width:          80,
	}
}

func (m Model) Init() tea.Cmd {
	return m.recipientInput.Focus()
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		inputWidth := msg.Width - 8
		if inputWidth < 24 {
			inputWidth = 24
		}
		if inputWidth > 72 {
			inputWidth = 72
		}
		m.recipientInput.SetWidth(inputWidth)
		m.messageInput.SetWidth(inputWidth)
		return m, nil

	case tea.KeyPressMsg:
		switch msg.String() {
		case "ctrl+c":
			return m, tea.Quit
		case "tab", "shift+tab":
			return m.switchFocus()
		case "enter":
			if m.focus == focusRecipient {
				return m.switchFocus()
			}
			m.queueCurrent()
			return m, nil
		}
	}

	var cmd tea.Cmd
	if m.focus == focusRecipient {
		m.recipientInput, cmd = m.recipientInput.Update(msg)
	} else {
		m.messageInput, cmd = m.messageInput.Update(msg)
	}
	return m, cmd
}

func (m Model) View() tea.View {
	var content strings.Builder

	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#2F8F6B"))
	labelStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#D0D5D8"))
	mutedStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#7D878C"))
	statusStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#D69E2E"))

	content.WriteString(titleStyle.Render("MESH CLIENT"))
	content.WriteString("\n")
	content.WriteString(mutedStyle.Render(fmt.Sprintf("Identity  %x", m.localHash)))
	content.WriteString("\n")
	content.WriteString(statusStyle.Render("Node not connected"))
	content.WriteString("\n\n")
	content.WriteString(labelStyle.Render(fmt.Sprintf("Saved Contacts (%d)", len(m.contacts))))
	content.WriteString("\n")
	if len(m.contacts) == 0 {
		content.WriteString(mutedStyle.Render("No imported contacts"))
	} else {
		for index, savedContact := range m.contacts {
			content.WriteString(fmt.Sprintf("%d  %s", index+1, savedContact.UserHash))
			if index < len(m.contacts)-1 {
				content.WriteString("\n")
			}
		}
	}
	content.WriteString("\n\n")

	content.WriteString(labelStyle.Render("Recipient"))
	content.WriteString("\n")
	content.WriteString(m.recipientInput.View())
	content.WriteString("\n\n")
	content.WriteString(labelStyle.Render("Message"))
	content.WriteString("\n")
	content.WriteString(m.messageInput.View())
	content.WriteString("\n\n")

	content.WriteString(labelStyle.Render(fmt.Sprintf("Local Queue (%d)", len(m.queue))))
	content.WriteString("\n")
	if len(m.queue) == 0 {
		content.WriteString(mutedStyle.Render("No pending messages"))
	} else {
		for index, queued := range m.queue {
			content.WriteString(fmt.Sprintf(
				"%d  %x  %s  %s",
				index+1,
				queued.Recipient,
				queued.Message.State,
				queued.Message.Body,
			))
			if index < len(m.queue)-1 {
				content.WriteString("\n")
			}
		}
	}
	if m.status != "" {
		content.WriteString("\n\n")
		content.WriteString(statusStyle.Render(m.status))
	}

	view := tea.NewView(content.String())
	view.AltScreen = true
	view.WindowTitle = "Mesh Client"
	return view
}

func (m Model) switchFocus() (Model, tea.Cmd) {
	if m.focus == focusRecipient {
		m.focus = focusMessage
		m.recipientInput.Blur()
		return m, m.messageInput.Focus()
	}

	m.focus = focusRecipient
	m.messageInput.Blur()
	return m, m.recipientInput.Focus()
}

func (m *Model) queueCurrent() {
	recipient, err := parseRecipient(m.recipientInput.Value(), m.contacts)
	if err != nil {
		m.status = "Choose a saved contact number or enter a 16-character recipient hash."
		return
	}

	body := strings.TrimSpace(m.messageInput.Value())
	if body == "" {
		m.status = "Message cannot be empty."
		return
	}
	if len([]byte(body)) > maxMessageBytes {
		m.status = fmt.Sprintf("Message exceeds the %d-byte plaintext target.", maxMessageBytes)
		return
	}

	m.queue = append(m.queue, queuedMessage{
		Recipient: recipient,
		Message:   message.NewOutbound(body),
	})
	m.messageInput.Reset()
	m.status = "Message queued locally."
}

func parseRecipient(value string, contacts []contact.Card) (security.UserHash, error) {
	trimmed := strings.TrimSpace(value)
	if len(trimmed) == security.UserHashSize*2 {
		return parseUserHash(trimmed)
	}
	if contactNumber, err := strconv.Atoi(trimmed); err == nil {
		if contactNumber < 1 || contactNumber > len(contacts) {
			return security.UserHash{}, fmt.Errorf("saved contact number is out of range")
		}
		return contacts[contactNumber-1].Hash()
	}
	return parseUserHash(trimmed)
}

func parseUserHash(value string) (security.UserHash, error) {
	decoded, err := hex.DecodeString(strings.TrimSpace(value))
	if err != nil || len(decoded) != security.UserHashSize {
		return security.UserHash{}, fmt.Errorf("invalid user hash")
	}
	var hash security.UserHash
	copy(hash[:], decoded)
	return hash, nil
}
