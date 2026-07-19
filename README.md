# Secure Offline-First LoRa Mesh Communication System

This repository contains the native Go client and Heltec WiFi LoRa 32 V3 firmware for a bounded four-node offline messaging system.

## Repository Layout

```text
client/      Go desktop client, SQLite history, security, packet handling, and TUI
firmware/    PlatformIO Arduino firmware for Heltec WiFi LoRa 32 V3
protocol/    Language-independent packet specification
```

## Implemented Foundation

- A versioned 36-byte outer packet header with a practical 200-byte packet limit.
- Matching Go and C++ packet codecs using network byte order.
- Persistent X25519 client identity stored with restricted file permissions.
- QR image generation and image-based contact import using X25519 public identities.
- Persistent local contacts that can be selected by number in the TUI.
- A minimal desktop GUI with conversation selection, QR contact actions, message composition, and delivery-state display.
- SQLite-backed contact names and chat history stored in the local client profile.
- HKDF-SHA-256 key derivation and AES-256-GCM authenticated encryption.
- Durable client-side waiting state before an encrypted packet is accepted by a node.
- A native Go TUI for recipient entry, short-message composition, and queue display.
- A PlatformIO firmware target that compiles for the Heltec WiFi LoRa 32 V3.

Messages created in the GUI currently remain in the truthful `waiting_for_node` state. LoRa transmission, the local HTTP API, persistent node queue, relay forwarding, mailbox delivery, and route repair require validation on the Heltec hardware and are not implemented yet.

## Requirements

- Go 1.26 or later
- PlatformIO Core 6.1 or later
- A C++17 host compiler for the portable firmware protocol test
- Linux desktop graphics libraries required by Fyne

## Commands

Run the desktop client:

```bash
make client
```

Run the developer TUI:

```bash
make tui
```

Generate a PNG containing your public contact identity:

```bash
cd client
go run ./cmd/mesh qr generate ../my-contact.png
```

Import a contact from a PNG or JPEG image:

```bash
cd client
go run ./cmd/mesh qr import ../received-contact.png
```

The QR image contains the X25519 public key and its derived user hash. The private key remains in the local client profile and is never included in the image. Public contact cards remain in `~/.config/mesh-client/contacts.json`; friendly contact names and chat history are stored in `~/.config/mesh-client/mesh.db`.

Run all Go tests:

```bash
make test
```

Build the Heltec firmware:

```bash
make firmware
```

Run the full available verification suite:

```bash
make verify
```
