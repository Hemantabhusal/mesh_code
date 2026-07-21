# Secure Offline-First LoRa Mesh Communication System

This repository contains the native Go client and Heltec WiFi LoRa 32 V3 firmware for a bounded four-node offline messaging system.

## Repository Layout

```text
client/      Go desktop client, SQLite history, security, and packet handling
firmware/    PlatformIO Arduino firmware for Heltec WiFi LoRa 32 V3
protocol/    Language-independent packet specification
```

## Implemented Foundation

- A Version 2 outer packet header shared by Go and C++, with a 44-byte header and a practical 220-byte packet limit.
- Matching Go and C++ packet codecs using network byte order.
- Persistent X25519 client identity stored with restricted file permissions.
- QR image generation and image-based contact import using X25519 public identities.
- A minimal desktop GUI with conversation selection, QR contact actions, message composition, and delivery-state display.
- SQLite-backed contact names and chat history stored in the local client profile.
- Authenticated HPKE using X25519, HKDF-SHA-256, and ChaCha20-Poly1305 with 48 bytes of cryptographic overhead.
- A portable bounded ETX selector that compares direct and one-relay candidates without fixed relay ordering.
- Durable client-side waiting state before an encrypted packet is accepted by a node.
- A PlatformIO firmware target that compiles for the Heltec WiFi LoRa 32 V3.
- A Phase 0 SX1262 diagnostic that exchanges numbered protocol packets, returns acknowledgements, applies CAD with bounded random backoff, and reports PDR, RSSI, SNR, and round-trip time.

Messages created in the GUI currently remain in the truthful `waiting_for_node` state. The route-scoring core is host-tested, but LoRa observations, route discovery, the local HTTP API, persistent node queue, relay forwarding, mailbox delivery, and route repair still require Heltec integration and field validation.

## Requirements

- Go 1.26 or later
- PlatformIO Core 6.1 or later
- A C++17 host compiler for the portable firmware protocol and routing tests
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

## Phase 0 Hardware Validation

The Phase 0 firmware uses one shared implementation with four PlatformIO environments: `node_a`, `node_b`, `node_c`, and `node_z`. Each node listens and responds by default. Any node can start a directional test from its serial console.

The initial radio profile is:

```text
Frequency:        866.0 MHz
Bandwidth:        125.0 kHz
Spreading factor: SF7
Coding rate:      4/5
Transmit power:   10 dBm
Preamble:         8 symbols
Sync word:        private LoRa sync word
```

Attach the correct antenna before powering or flashing a board. Label the physical boards before assigning firmware IDs. Flash one board at a time:

```bash
make firmware-upload NODE=node_a PORT=/dev/ttyUSB0
make firmware-upload NODE=node_b PORT=/dev/ttyUSB0
make firmware-upload NODE=node_c PORT=/dev/ttyUSB0
make firmware-upload NODE=node_z PORT=/dev/ttyUSB0
```

The OLED is intentionally not used during this radio validation, so a blank display after flashing is expected. Open the serial console for the board connected to the laptop:

```bash
make firmware-monitor PORT=/dev/ttyUSB0
```

Available commands are:

```text
help
status
probe <destination_node> <packet_count>
```

For a short A-to-B check, power Node B and enter this on Node A:

```text
probe 2 10
```

For the Phase 0 measurement, use:

```text
probe 2 100
```

The initiating node reports each acknowledgement and prints a final summary containing transmitted packets, acknowledged packets, timeouts, CAD-busy observations, PDR, and round-trip time. Test the reverse direction by opening Node B's console and entering `probe 1 100` while Node A is powered.

Successful compilation is not evidence of radio delivery. Record the measured result in `actual_progress.md` only after the physical test completes.
