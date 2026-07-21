# Coding Session Handoff

> **Prepared:** 2026-07-21  
> **Purpose:** Provide brief context before inspecting the codebase.

## Reading Order

1. `project_flow.md` for the current skelaton architecture.
2. `README.md` for the repository layout and commands.
3. `actual_progress.md` for completed work till now and hardware evidence.
4. `phase_flow.md` for the adjustable development roadmap.

Treat the source code and tests as the final authority when a document is outdated.

## Development Context

Some client, protocol, security, queue-state, and routing code was prepared before the Heltec hardware arrived. The boards are now available, so development should continue through `phase_flow.md` using real hardware at each relevant step. Preserve the useful existing code rather than restarting automatically, but do not treat its current design as fixed. When a phase reaches that code, inspect it against the real integration requirements and modify or replace its logic where testing shows that a different design is needed.

## System Boundary

The project uses four Heltec WiFi LoRa 32 V3 nodes labelled A, B, C, and Z. Laptop clients handle the GUI, user identity, encryption, contacts, and chat history. The nodes handle local client connectivity and LoRa communication. They will later provide ciphertext queueing, mailbox delivery, forwarding, and route repair.

Physical labels are separate from numeric protocol IDs. Serial paths such as `/dev/ttyUSB0` are used only for flashing and diagnostics and may change after reconnection.

## Existing Coding Foundation

### Go Client

The Fyne desktop client provides contact selection, conversation display, message composition, QR identity export, and QR image import. SQLite stores local contact names, chat history, and message states. A sent GUI message currently remains in `waiting_for_node` because client-to-node communication has not been implemented.

Each client profile owns a persistent X25519 identity. QR contact cards contain only the public key and its derived user hash. Authenticated HPKE is implemented with X25519, HKDF-SHA-256, and ChaCha20-Poly1305. The cryptographic code passes host tests but is not yet connected to the complete GUI-to-radio flow.

### Packet and Routing Code

Matching Go and C++ packet codecs implement the current binary packet format with a 44-byte header and a practical 220-byte packet target. Packet types and message-state models are defined, but several associated runtime behaviors are still pending.

The C++ routing module can compare direct and one-relay candidates using ETX. It handles stale observations, deterministic ties, and a switching margin. It is host-tested but does not yet receive live radio observations or forward packets.

### Firmware

The firmware uses C++17 because the Arduino ESP32 framework and RadioLib expose C++ APIs. The reusable SX1262 transport supports reception, transmission, CAD, bounded backoff, and radio measurements.

The current firmware source is a clean post-Phase-0 bootstrap. It initializes the radio, listens continuously, validates packet headers, and logs received metadata. It has been compiled for all four node profiles but has not yet been flashed over the diagnostic Phase 0 firmware on the boards.

## Current Implementation Boundary

The following are not yet integrated:

- node Wi-Fi access point and local HTTP API;
- Go client connection to a node;
- complete encrypted messaging over real hardware;
- persistent node queue and mailbox behavior;
- multi-user node support;
- live routing observations, relay forwarding, and route repair.

Do not add fake simulations or temporary delivery behavior. Build each feature as a small hardware-tested increment.

## Working Tree Note

Phase 0 cleanup and documentation changes may still be uncommitted. Inspect `git status` and `git diff` before editing, preserve existing work, and record new hardware evidence only after it has been physically verified.
