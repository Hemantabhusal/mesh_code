package gui

import (
	"fmt"
	"strings"
)

// friendlyNodeError converts raw node/network errors into short, actionable
// text for the status line. It deliberately hides URLs, HTTP internals, and
// Go context errors such as:
//
//	Node connection: contact node: Get "http://192.168.4.1/v1/status": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
//
// and shows instead what the user can actually do about it.
func friendlyNodeError(err error) string {
	if err == nil {
		return ""
	}
	message := err.Error()
	lower := strings.ToLower(message)

	switch {
	case strings.Contains(lower, "context deadline exceeded") ||
		strings.Contains(lower, "client.timeout") ||
		strings.Contains(lower, "awaiting headers") ||
		strings.Contains(lower, "i/o timeout") ||
		strings.Contains(lower, "timed out"):
		return "Node not responding. Join a MeshNode Wi-Fi access point, then tap Sync now."
	case strings.Contains(lower, "connection refused") ||
		strings.Contains(lower, "actively refused") ||
		strings.Contains(lower, "no connection could be made"):
		return "No node answered on this Wi-Fi. Join a MeshNode access point, then tap Sync now."
	case strings.Contains(lower, "no route to host") ||
		strings.Contains(lower, "network is unreachable"):
		return "Can't reach the node on this network. Join MeshNode Wi-Fi, then tap Sync now."
	case strings.Contains(lower, "no such host"):
		return "Node address not found on this network. Join MeshNode Wi-Fi, then tap Sync now."
	case strings.Contains(lower, "unauthorized") ||
		strings.Contains(lower, "401") ||
		strings.Contains(lower, "not registered"):
		return "Node session expired. Tap Sync now to reconnect."
	case strings.Contains(lower, "registry_full") ||
		strings.Contains(lower, "503"):
		return "This node is full right now. Try another MeshNode access point."
	case strings.Contains(lower, "radio is unavailable") ||
		strings.Contains(lower, "radio unavailable"):
		return "Node radio unavailable. Reconnect the node, then tap Sync now."
	case strings.Contains(lower, "peer node unknown"):
		return "Finding contact's node over LoRa… Make sure they are connected to their MeshNode, then try again."
	case strings.Contains(lower, "queue_full"):
		return "Node queue is full. Wait a moment, then tap Sync now."
	case strings.Contains(lower, "192.168.4.1") ||
		strings.Contains(lower, "http://") ||
		strings.Contains(lower, "dial tcp") ||
		strings.Contains(lower, "context canceled"):
		return "Node connection failed. Confirm you're joined to MeshNode Wi-Fi, then tap Sync now."
	default:
		// Keep short local/state errors (validation, limits) verbatim, but
		// never dump a long technical string into the status line.
		if len(message) <= 90 && !strings.Contains(message, "://") {
			return message
		}
		return fmt.Sprintf("Node connection failed. Join MeshNode Wi-Fi, then tap Sync now.")
	}
}
