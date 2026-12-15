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
- A verified SX1262 transport with continuous reception, CAD, bounded random backoff, and RSSI/SNR reporting.
- A host-verified Phase 1 local API implementation with a Heltec Wi-Fi access point,
  bounded volatile client sessions, and versioned status/register/send/pull endpoints.
- A Go node API client with explicit timeouts and truthful GUI node-connection status.
- Direct Version 2 DATA packet construction with a versioned 100-byte text
  envelope and authenticated HPKE protection in the client.
- Direct LoRa forwarding with CAD/backoff and metadata-only serial logs.
- Bounded LittleFS-backed sender queues and recipient-separated inboxes that
  survive restart, retry automatically, and use non-destructive client pulls.
- Node-level custody acknowledgements plus HPKE-authenticated client delivery
  acknowledgements; only the latter can produce the visible `delivered` state.
- Opt-in **Nearby** pairing over LoRa: while both users enable a 2-minute
  pairing window on their own nodes, the nodes exchange public contact cards
  directly (TTL 1, RAM-only, a bounded burst of at most a few packets), each
  user accepts and compares a 6-digit verification code, and both sides save
  the contact without a QR image. QR exchange remains available as fallback.

Phase 2 passed its physical acceptance run on logical Nodes A and Z: 20 direct
A-to-Z messages and one reverse message were received and decrypted, the
message-size and recipient checks passed, serial output remained metadata-only,
and reset cleared the volatile inbox as designed.

Phase 3 passed physical acceptance on Nodes A and Z. A successful submission
becomes `queued_on_node` only after the local node reports durable LittleFS
acceptance. That still does not mean recipient delivery: the GUI shows
`delivered` only after verifying the recipient client's authenticated
acknowledgement. Physical checks covered destination-mailbox restart recovery,
sender retry after restart, bounded expiry and terminal queue cleanup. Relay
forwarding and route repair remain later-phase work.

## Requirements

- Go 1.26 or later
- PlatformIO Core 6.1 or later
- A C++17 host compiler for the portable firmware protocol and routing tests
- Linux desktop graphics libraries required by Fyne

## Commands

Run the desktop client:

```bash
make gui
```

For direct two-node testing, use separate client profiles and configure the
other node as the direct peer. From the repository root, launch the Node A user
while connected to `MeshNode-1` with:

```bash
MESH_PROFILE_DIR="$HOME/.config/mesh-client-a/mesh-client" \
MESH_DIRECT_PEER_NODE_ID=4 \
make gui
```

After manually switching the laptop to `MeshNode-4`, launch the Node Z user
with:

```bash
MESH_PROFILE_DIR="$HOME/.config/mesh-client-z/mesh-client" \
MESH_DIRECT_PEER_NODE_ID=1 \
make gui
```

Exchange the two public contact QR images once. Use **Check messages** on the
profile connected and registered with the destination node. The application
does not switch Wi-Fi networks or poll messages in the background.

Use **My QR** in the desktop client to display or save your public contact identity. Use **Add Contact** to import another user's QR from a PNG or JPEG image. A QR image contains only the X25519 public key and its derived user hash; the private key never leaves the local client profile.

## Local Data

The client stores its SQLite database as `mesh-client/mesh.db` inside the operating system's user configuration directory by default:

- Linux: `~/.config/mesh-client/mesh.db`
- Windows: `%AppData%\mesh-client\mesh.db`
- macOS: `~/Library/Application Support/mesh-client/mesh.db`

Set `MESH_PROFILE_DIR` to an absolute path to select a separate profile on any
supported operating system. The identity, `contacts.json`, generated QR image,
and `mesh.db` are stored directly in that directory. Relative paths are
rejected.

Windows PowerShell development launch:

```powershell
cd client
$env:MESH_PROFILE_DIR = "$env:APPDATA\mesh-client-a"
$env:MESH_DIRECT_PEER_NODE_ID = "4"
go run -tags migrated_fynedo ./cmd/mesh-gui
```

macOS development launch:

```bash
cd client
MESH_PROFILE_DIR="$HOME/Library/Application Support/mesh-client-a" \
MESH_DIRECT_PEER_NODE_ID=4 \
go run -tags migrated_fynedo ./cmd/mesh-gui
```

## Phase 4 Two-Laptop Profiles

Each GUI process must have a unique absolute profile directory; otherwise the
processes would share one identity, contact list, and history database. The GUI
displays the profile name and full user hash in the left panel so simultaneous
users can be distinguished.

Physical acceptance used one Windows profile connected to `MeshNode-1` and two
Linux profiles sharing `MeshNode-4`. On Linux, open two terminals at the
repository root:

```bash
MESH_PROFILE_DIR="$HOME/.config/mesh-client-z1" \
MESH_DIRECT_PEER_NODE_ID=1 \
make gui
```

```bash
MESH_PROFILE_DIR="$HOME/.config/mesh-client-z2" \
MESH_DIRECT_PEER_NODE_ID=1 \
make gui
```

On the Windows laptop connected to `MeshNode-1`, open PowerShell in the
repository's `client` directory:

```powershell
$env:MESH_PROFILE_DIR = "$env:APPDATA\mesh-client-a"
$env:MESH_DIRECT_PEER_NODE_ID = "4"
.\mesh-gui.exe
```

The Windows user imports both Linux contacts, and each Linux user imports the
Windows contact. Physical acceptance passed with messages addressed to Z1 and
Z2 appearing only in the intended profile, plus reverse messages from both
Linux users to the Windows user.

While connected, the GUI synchronizes its node mailbox and delivery state every
two seconds. If the GUI starts on another network, failed node discovery waits
nine seconds before trying again; switching to the configured node hotspot then
connects and synchronizes without restarting the GUI. Empty automatic checks do
not replace the current status text, overlapping checks are skipped, and a
failed automatic check waits nine seconds before retrying. **Sync now** remains
available as a manual fallback.

The database contains friendly contact names and local chat history. Public contact cards are stored beside it in `contacts.json`, while the private identity remains in the same protected client profile. These files should not be shared or committed.

Each client profile represents one user identity. Contact names are private local aliases keyed by the contact's user hash; they are not transmitted over LoRa or stored by a node. Phase 2 testing uses one client identity per node. Multiple users sharing one node are not claimed until Phase 4.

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

## Hardware Baseline

Phase 0 is complete. All four Heltec boards transmitted and received successfully, the C/Z pair achieved 100% PDR in both 100-packet directions, and a controlled contention test confirmed CAD with randomized backoff. Detailed evidence is recorded in `actual_progress.md`.

The current default radio profile is:

```text
Frequency:        866.0 MHz
Bandwidth:        125.0 kHz
Spreading factor: SF8
Coding rate:      4/5
Transmit power:   15 dBm
Preamble:         8 symbols
Sync word:        private LoRa sync word
```

Attach the correct antenna before powering or flashing a board. The PlatformIO environments assign numeric test IDs; labels such as A, B, C and Z are physical topology labels and are not transmitted as node names. Flash a selected profile by supplying the serial port detected on the current machine:

```bash
make firmware-upload NODE=node_a PORT=<serial-port>
```

The firmware does not depend on a USB device name at runtime. Serial paths are used only for flashing and diagnostics and may change whenever boards are reconnected. The current firmware initializes the radio, listens continuously, validates direct DATA packets, forwards opaque bytes, and reports metadata without printing ciphertext or plaintext.

Open the serial console when diagnostics are needed:

```bash
make firmware-monitor PORT=<serial-port>
```

## Local API And Phase 3 Durable Boundary

The development firmware creates a WPA2 access point named `MeshNode-<node-id>`.
The current development password is `mesh-phase1`, and the node API uses the
default ESP32 AP address `http://192.168.4.1`.

The native client reads an optional `MESH_NODE_URL` environment variable and
uses the default address when it is unset. Local API v2 exposes:

```text
GET  /v1/status
POST /v1/register
POST /v1/send
GET  /v1/pull
POST /v1/pull/ack
GET  /v1/outbox
POST /v1/outbox/ack
POST /v1/delivery/confirm
POST /v1/discovery/enable
POST /v1/discovery/disable
GET  /v1/discovery
POST /v1/discovery/announce
POST /v1/discovery/respond
```

`POST /v1/send` reports `accepted_durable` only after the opaque packet is in a
bounded LittleFS snapshot. The node retries without a connected client and the
destination stores received ciphertext durably. `GET /v1/pull` returns up to
four packets without removing them; the authenticated client removes each one
through `/v1/pull/ack` after processing it. `/v1/outbox` synchronizes transport
states after reconnect. After persisting an `expired` state locally, the client
uses `/v1/outbox/ack` to remove that terminal ciphertext so it cannot occupy a
bounded queue slot forever. A transport-only DELIVERY_ACK removes itself after
its final unsuccessful retry because it has no user-visible outbox state.
`/v1/delivery/confirm` removes the original DATA record only after the sender
client verifies the HPKE-protected DELIVERY_ACK.

Durable acceptance is local custody, not final delivery. A packet can still
expire after bounded retries or be rejected when a queue is full.

After flashing a node and connecting the laptop to its access point, run the
opt-in physical API check with:

```bash
cd client
MESH_NODE_INTEGRATION_URL=http://192.168.4.1 go test -count=1 -run TestHardwareLocalAPI -v ./internal/nodeapi
```

## Nearby LoRa Pairing (public-key exchange without QR)

Each laptop only ever talks Wi-Fi to **its own** node; the two nodes are on
separate `MeshNode-<id>` access points, so laptop-to-laptop LAN discovery
cannot cross between them. Nearby pairing instead lets the **nodes exchange
the public contact cards over LoRa** while both users explicitly enable
pairing, which is designed for the two users (and nodes) being in direct
radio range — for example within 50 m with no relay in between.

To test it:

1. Flash both nodes with firmware `0.6.0-dev` (`make firmware-upload NODE=node_a|node_z PORT=<serial>`).
2. Connect each laptop to its own node's access point and launch the GUI
   with separate profiles as in the Phase 4 setup above.
3. On **both** GUIs, click **Nearby** within a few seconds of each other and
   keep them in direct LoRa range.
4. The user who sees a pairing request message clicks **Accept**; the
   accepting node sends its card back over LoRa. Both screens show the same
   6-digit verification code — compare it out loud, then both click
   **Confirm & Save** and set a local name for the new contact.
5. Pairing turns itself off after 2 minutes or as soon as a contact is saved.

Traffic and safety bounds: pairing is silent while disabled; an announce is
repeated at most 3 times and an accept at most 2 times (each roughly
0.2 s of airtime), discovery packets are TTL 1 and never enter the durable
LittleFS queues, nodes only transmit discovery when no durable DATA packet
is due (after the same CAD/backoff as messages), and pending cards live only
in each node's RAM for the pairing window. Serial logs stay metadata-only
(`DISCOVERY_RX` / `DISCOVERY_TX` with node IDs and status). Two users sharing
a **single** node cannot discover each other this way because the shared node
cannot receive its own broadcast; use QR exchange for that same-node case.
