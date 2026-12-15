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
| 3. Mailbox, ACK and offline queue | Complete | A/Z hardware proved durable offline delivery, destination and sender restart recovery, bounded expiry, authenticated final delivery and terminal cleanup. |
| 4. Multiple users per node | Complete | Two independent Linux profiles shared Node Z while a Windows profile used Node A; bidirectional recipient isolation passed physically. |
| Nearby Wi-Fi pairing | Implemented, hardware acceptance pending | GUI Nearby now uses mDNS + TCP over any shared Wi-Fi/LAN with zero LoRa pairing traffic; loopback handshake and delete-flow tests pass. LoRa node pairing transport remains implemented in firmware but is no longer used by the GUI. Physical two-laptop hotspot test still to run. |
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

The local node API, direct encrypted messaging, durable queues, restart
recovery and authenticated delivery acknowledgement are physically verified on
Nodes A and Z. Relay forwarding and route repair remain later-phase work.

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

Phase 4 is complete. Development is intentionally paused before Phase 5; the
next phase will not begin until its scope is reviewed and explicitly approved.
The physically verified mapping is Node A on `/dev/ttyUSB0` with node ID 1 and
Node Z on `/dev/ttyUSB1` with node ID 4.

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

**Phase 2 boundary:** At Phase 2 completion both node queues were volatile;
`accepted_volatile` and `queued_on_node` were not delivery claims. Phase 3 now
implements and physically verifies LittleFS custody, retries and authenticated
delivery acknowledgement.

## Phase 3 Summary

**Objective:** Preserve direct encrypted packets across client disconnection
and node restart, retry them autonomously, and distinguish node custody from
authenticated end-user delivery.

**Implemented boundary:** Firmware 0.5.0-dev uses fixed-capacity in-memory
indexes backed by one versioned CRC32-protected LittleFS snapshot. Mutations are
written to a temporary file and renamed before API success. DATA and
DELIVERY_ACK packets retry with bounded exponential delay and jitter. A durable
destination sends a header-only CUSTODY_ACK; final `delivered` state requires
the sender client to open and validate an HPKE-protected DELIVERY_ACK.

Local API v2 reports `accepted_durable`, persistent queue depths, per-user
outbox states, non-destructive pull, authenticated pull removal, verified
delivery cleanup and authenticated removal after the client persists an
`expired` terminal state. The GUI displays submitting, durable queueing,
transmitting/retrying, waiting for delivery acknowledgement, delivered and
expired states.

**Software evidence:**

| Check | Result |
|---|---|
| Client | ACK envelope, history transitions, durable API contracts, ACK ordering, duplicate ACK resend and forged ACK rejection pass |
| Firmware state | Snapshot recovery/corruption, write failure, retry/expiry, duplicate custody, queue limits, recipient separation and removal pass portable C++ tests |
| Builds | Node A, B, C and Z compile; A uses 16.8% RAM and 24.7% application flash |
| Full gate | `make verify` passed Go tests, Go vet, protocol, routing, local API state and Node A build |

**Physical evidence:**

| Check | Result |
|---|---|
| Offline recipient | `P3-AZ-01` remained in Z's durable inbox until its client connected; authenticated ACK changed A to `Delivered` and both active depths returned to zero |
| Destination restart | `P3-RESTART-01` survived a hard reset of Z before client pull, then decrypted and completed delivery |
| Bounded expiry | With Z held offline, `P3-SENDER-RESTART-01` stopped after eight transmissions and restored as `Expired` after A reboot |
| Sender restart | `P3-RETRY-AFTER-RESTART` resumed with the same message ID after A reboot, reached Z, and completed authenticated delivery |
| Terminal cleanup | An observed expired record returned HTTP 204 from authenticated `/v1/outbox/ack`; A then reported queue depth 0 |
| Final node state | A and Z reported API v2, firmware 0.5.0-dev, `radio_ready=true`, queue depth 0 and inbox depth 0 |

**Outcome:** Phase 3 passed its physical exit condition on 2026-07-22.
CUSTODY_ACK prevents unnecessary retry but is not cryptographic delivery proof;
only DELIVERY_ACK changes user-visible delivery. Queue-full and forged-ACK
boundaries remain covered by deterministic host tests rather than additional
physical repetition.

## Phase 4 Summary

**Objective:** Allow two independent client identities to share one Heltec node
without exposing or removing each other's mailbox packets.

**Implemented boundary:** Firmware maintains a bounded two-client registry and
separates durable inbox access by authenticated recipient hash. Each desktop
process uses an independent profile containing its own identity, contacts and
history. The GUI displays the profile name and full user hash so simultaneously
running users can be distinguished.

**Physical evidence:**

| Check | Result |
|---|---|
| Test topology | One Windows profile through Node A; two Linux profiles simultaneously registered through Node Z |
| Recipient isolation | Messages addressed to Z1 appeared only in Z1; messages addressed to Z2 appeared only in Z2 |
| Reverse communication | Both Linux identities sent messages back to the Windows identity through the shared node |
| Delivery lifecycle | Intended messages were received and their delivery states completed normally |
| Cross-platform execution | The native Go/Fyne client built and ran on Windows 11 as well as Linux |

**Outcome:** Phase 4 passed its physical exit condition on 2026-07-22. The test
proves two users can share one node under low traffic. It does not claim a
simultaneous two-users-on-each-node run, which is unnecessary for the stated
exit condition.

## Nearby Wi-Fi Pairing Summary

**Objective:** Exchange public X25519 contact cards between nearby laptop
users without QR images and without using LoRa airtime for pairing.

**Implemented boundary:** The GUI **Nearby** button now starts a laptop-local
Wi-Fi session: mDNS/DNS-SD advertises `_meshnearby._tcp` with only a truncated
identity hint, browsing lists peers on the same Wi-Fi LAN (phone/laptop
hotspot, router, or temporarily the same MeshNode AP), and full validated
cards plus session nonces move over a short TCP handshake. The receiving user
must explicitly accept; both sides then compare the same 6-digit code derived
from both public keys and nonces and save through the shared
`AddContactCard` path. No MeshNode connection is required for exchange, and
identities (profile keys) are unchanged by switching networks afterwards;
messaging continues over each user's own node/LoRa link. The earlier LoRa
node pairing packets (`CONTACT_ANNOUNCE`/`CONTACT_ACCEPT`) and firmware
`/v1/discovery*` endpoints remain implemented but are dormant: the GUI no
longer transmits pairing traffic over LoRa. **Add Contact** (QR file import)
was removed from the GUI; My QR display remains.

**GUI conversation actions:** Holding (long-press / right-click) a
conversation name opens **Delete messages** (both directions, local device
only) and **Delete user** (contact card + local alias + all local messages),
each behind a confirmation dialog. Deletion cannot affect the other user's
device or packets still held by nodes.

**Evidence (host/build):** Go tests cover the loopback Wi-Fi handshake
(accept and reject), card/SAS validation, `AddContactCard`, local
message/user deletion, hold-button secondary-tap reporting, and Nearby
start/stop state. Portable C++ tests still cover the dormant firmware
discovery state. `make verify` results recorded at commit time.

**Physical acceptance (pending, user test):** Put both laptops on one
hotspot/Wi-Fi, enable Nearby on both, send/accept, compare codes, save, then
reconnect each laptop to its own `MeshNode-<id>` AP and exchange a normal
encrypted LoRa message.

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
