# Actual Development Progress

> **Last updated:** 2026-07-22
> **Purpose:** Record only implemented or physically verified work.
> **Roadmap:** `phase_flow.md` defines the adjustable development order.

## Recording Rules

- Mark a phase complete only after its exit condition passes.
- Keep planned behavior separate from verified behavior.
- Treat hardware measurements as the source of truth for radio behavior.
- Update the proposal or report only from repeatable results.

## Current Status

| Phase | Status | Verified boundary |
|---:|---|---|
| 0. Hardware and raw LoRa | Complete | Four boards tested; 100-packet bidirectional PDR and CAD/backoff verified. |
| 1. Wi-Fi AP and local API | Complete | Go client completed status, registration, authenticated send and empty pull against physical Nodes A and Z. |
| 2. Identity, E2EE and direct messaging | Complete | Twenty A-to-Z decryptions, one reverse message, recipient isolation, size rejection, metadata-only logs and RAM-loss-on-reset passed physically. |
| 3. Mailbox, ACK and offline queue | Partially designed | Client history states exist; persistent node queue and mailbox are not implemented. |
| 4. Multiple users per node | Not started | Multi-client node behavior is not implemented. |
| 5. One-hop relay | Algorithm foundation | ETX candidate selection passes host tests; hardware forwarding is not implemented. |
| 6. Route repair | Algorithm foundation | Candidate selection exists; failure detection and hardware recovery are not integrated. |
| 7. Evaluation and demo hardening | Not started | Phase 0 measurements exist, but formal scenario evaluation has not started. |

## Phase 0 Summary

**Objective:** Verify the Heltec boards, SX1262 radios, antennas, firmware toolchain and basic channel-access behavior before adding application features.

**Implementation:** All four Heltec WiFi LoRa 32 V3 boards were flashed with unique numeric node IDs and a common 866 MHz profile. The reusable RadioLib transport supports continuous interrupt-driven reception, transmission, CAD and bounded random backoff. The initial short blocking receive windows missed most packets; replacing them with continuous reception raised the measured PDR from 10% to 100%.

**Final evidence:**

| Test | Result |
|---|---|
| Board coverage | A, B, C and Z each transmitted and received successfully |
| A to B extended check | 50/50 acknowledged, 100% PDR |
| C to Z acceptance run | 100/100 acknowledged, 262.36 ms average RTT |
| Z to C acceptance run | 100/100 acknowledged, 259.55 ms average RTT |
| Channel contention | CAD busy detected; randomized backoff of 59 ms applied |
| Firmware verification | Go tests, Go vet, portable C++ tests and all four PlatformIO environments passed |

**Outcome:** Phase 0 passed its minimum 90% PDR threshold with 100% measured PDR in both acceptance directions. All boards completed physical TX/RX checks, and controlled contention confirmed listen-before-talk behavior. Longer indoor and outdoor range tests remain evaluation work rather than a Phase 1 blocker.

## Existing Software Foundation

- Go/Fyne desktop client with local contact names, QR contact import and SQLite history.
- Persistent X25519 client identity and authenticated HPKE message protection.
- Matching Go and C++ packet codecs with a practical 220-byte packet limit.
- Host-tested bounded ETX selection for direct and one-relay candidates.
- Truthful client-side waiting state before a node accepts an outbound packet.

The local node API and Phase 2 direct encrypted messaging path are physically
verified. Persistent node queues,
authenticated acknowledgements, relay forwarding and route repair remain
later-phase work.

## Phase 1 Summary

**Objective:** Establish a bounded local client-to-node API without claiming LoRa delivery or durable custody.

**Implementation:** Each node starts a WPA2 access point and a versioned HTTP API for status, registration, authenticated volatile send and mailbox pull. The Go client uses explicit timeouts and reports a connection only after status and registration succeed. Accepted local packets remain volatile and are logged only as metadata; Phase 1 does not transmit them over LoRa.

**Final evidence:**

| Test | Result |
|---|---|
| Node A (`/dev/ttyUSB1`) | `MeshNode-1`, node ID 1, `radio_ready=true`; hardware API test passed in 0.09 s |
| Node Z (`/dev/ttyUSB0`) | `MeshNode-4`, node ID 4, `radio_ready=true`; hardware API test passed in 0.06 s |
| Authentication | Unauthenticated `/v1/pull` returned HTTP 401 on both nodes |
| Firmware observation | `LOCAL_PACKET_ACCEPTED` logged on both nodes without plaintext |
| Host validation | Registration replacement, malformed/oversized packets, sender mismatch and bounded queue behavior passed |
| Build coverage | Node A, B, C and Z PlatformIO profiles compiled successfully; A and Z were flashed and physically tested |

**Outcome:** Phase 1 passed its exit condition on two physical nodes. Radio initialization remained healthy while Wi-Fi and HTTP were active. Actual LoRa forwarding of client packets, persistent custody and mailbox delivery are intentionally not claimed by this phase.

## Next Milestone

Review the completed Phase 2 boundary, then plan Phase 3 persistent LittleFS
custody, retries, authenticated acknowledgements and status synchronization.

## Phase 2 Summary

**Objective:** Exchange short authenticated encrypted messages directly between
two client identities through Node A and Node Z without claiming persistence or
delivery acknowledgements.

**Implemented boundary:** The client persists plaintext history, builds a
versioned text envelope, authenticates and encrypts it with HPKE, and submits a
Version 2 direct DATA packet. Firmware validates direct-packet invariants,
performs CAD/backoff, transmits opaque bytes over LoRa, and places valid received
packets in an eight-packet RAM inbox separated by recipient hash. An
authenticated pull removes at most four packets per response; the client
decrypts, rejects invalid packets, suppresses replays persistently, and refreshes
the selected GUI conversation only when **Check messages** is pressed.

**Host/build evidence:**

| Check | Result |
|---|---|
| Inner packet budget | 100-byte UTF-8 body produces a 204-byte packet within the 220-byte limit |
| Security path | Authenticated HPKE round trip, tamper/wrong-recipient rejection, and no plaintext packet bytes pass tests |
| History | Outgoing compare-and-set state changes and sender/message replay rejection pass tests |
| Firmware state | Direct invariants, bounded outbound/inbound queues, recipient separation, and authenticated removal pass native tests |
| GUI | Asynchronous send, truthful failure state, explicit sync, and peer-node configuration pass repeated tests |
| Firmware builds | Node A and Node Z Phase 2 profiles compile successfully |

**Physical evidence:**

| Check | Result |
|---|---|
| A to Z direct path | 20/20 messages received and decrypted in batches of five |
| Z to A reverse path | 1/1 message received and decrypted |
| Recipient isolation | Wrong identity pulled 0 packets while all five correct-recipient packets remained; focused wrong-recipient HPKE test passed |
| Maximum body | 101-byte message rejected before node submission with unchanged node depths |
| Metadata-only logs | Unique plaintext marker absent; serial showed message ID, node IDs, length, duration, RSSI and SNR only |
| Volatile inbox | Confirmed hard reset changed Node Z inbox depth from 1 to 0 |
| Measured radio range | 112-120 byte packets, 208-218 ms TX, RSSI -15 to -19 dBm, SNR 11.8-13.8 dB |

**Outcome:** Phase 2 passed its physical exit condition on 2026-07-22.

**Known boundary:** Both node queues are volatile. `accepted_volatile` and
`queued_on_node` are not delivery claims. Radio failures, node reset, or inbox
overflow can lose a packet. Persistent LittleFS custody, retries, and
authenticated delivery acknowledgement are Phase 3 work.

## Entry Template

```text
Date and phase:
Objective:
Implementation or test performed:
Evidence or command:
Measured result:
Known limitation:
Next action:
```
