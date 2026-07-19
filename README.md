# Secure Offline-First LoRa Mesh Communication System

This repository contains the native Go client and Heltec WiFi LoRa 32 V3 firmware for a bounded four-node offline messaging system.

## Repository Layout

```text
client/      Go desktop client, SQLite history, security, and packet handling
firmware/    PlatformIO Arduino firmware for Heltec WiFi LoRa 32 V3
protocol/    Language-independent packet specification
```

## Implemented Foundation

- A versioned 36-byte outer packet header with a practical 200-byte packet limit.
- Matching Go and C++ packet codecs using network byte order.
- Persistent X25519 client identity stored with restricted file permissions.
- QR image generation and image-based contact import using X25519 public identities.
- A minimal desktop GUI with conversation selection, QR contact actions, message composition, and delivery-state display.
- SQLite-backed contact names and chat history stored in the local client profile.
- HKDF-SHA-256 key derivation and AES-256-GCM authenticated encryption.
- Durable client-side waiting state before an encrypted packet is accepted by a node.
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

Use **My QR** in the desktop client to display or save your public contact identity. Use **Add Contact** to import another user's QR from a PNG or JPEG image. A QR image contains only the X25519 public key and its derived user hash; the private key never leaves the local client profile.

## Local Data

The client stores its SQLite database as `mesh-client/mesh.db` inside the operating system's user configuration directory:

- Linux: `~/.config/mesh-client/mesh.db`, unless `XDG_CONFIG_HOME` is set
- Windows: `%AppData%\mesh-client\mesh.db`
- macOS: `~/Library/Application Support/mesh-client/mesh.db`

The database contains friendly contact names and local chat history. Public contact cards are stored beside it in `contacts.json`, while the private identity remains in the same protected client profile. These files should not be shared or committed.

Each client profile represents one user identity. Contact names are private local aliases keyed by the contact's user hash; they are not transmitted over LoRa or stored by a node. The planned node API may serve several client identities and maintain ciphertext mailboxes by destination hash, but that multi-client behavior is not implemented in the current firmware.

## Desktop Platforms

The GUI is intended for Linux, Windows, and macOS through Fyne. It is currently built and tested on Linux. Windows and macOS releases still require native builds and testing on those operating systems before they can be treated as supported distributions.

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
