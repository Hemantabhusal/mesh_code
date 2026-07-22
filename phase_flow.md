# Secure Offline-First LoRa Mesh Communication System
## Detailed Phase Flow

> **Status:** Draft v3 - active implementation roadmap  
> **Source architecture:** `project_flow.md`  
> **Hardware target:** 4x Heltec WiFi LoRa 32 V3 i.e. ESP32-S3 + SX1262  
> **Client target:** Native Go/Fyne desktop client  
> **Firmware target:** C/C++ using Arduino framework first, ESP-IDF if needed  
> **Update rule:** This file should change during development when hardware behavior, implementation risk, or demo scope changes.  
> **Verified progress:** `mesh_code/actual_progress.md`  

---

## 0. Purpose Of This Document

`project_flow.md` defines the current architecture and project scope. It is the design baseline, but implementation details may change when tests on real hardware provide better evidence.

This file defines how to build that architecture in a controlled order. It is intentionally practical: each phase has entry conditions, tasks, tests, deliverables, and exit conditions. If a phase does not meet its exit condition, the next phase should not depend on it.

The development goal is not to build every possible feature. The goal is to produce a reliable final-year prototype that demonstrates:

```text
- native client-side E2EE
- one or two users sharing a Heltec node
- short encrypted LoRa messaging
- direct delivery
- one-hop relay
- route repair through alternate one-hop route
- persistent sender-node delivery queue
- destination-node mailbox for offline clients
- automatic retry without a connected sender client
- authenticated DELIVERY_ACK
- measured demo output
```

---

## 1. Global Development Principles

### 1.1 Build On Real Hardware Early

The Heltec boards must be used from the beginning. Simulation can help with edge cases, but it must not become the main proof of correctness.

Every major protocol decision must be checked against:

```text
- payload size
- airtime
- half-duplex behavior
- RSSI/SNR
- retry behavior
- Wi-Fi AP and LoRa coexistence
- packet loss under indoor demo conditions
```

### 1.2 Keep The Split Clear

Native Go client owns:

```text
- user identity
- private keys
- E2EE
- sender authentication
- contact trust
- plaintext history
- local message record
- delivery-state display
- node status synchronization
- metrics display
```

Heltec owns:

```text
- Wi-Fi AP
- local HTTP packet API
- small client registry
- bounded persistent encrypted TX queue
- automatic retry and expiry scheduler
- bounded encrypted recipient mailbox
- LoRa TX/RX
- CAD/listen-before-talk
- RSSI/SNR reporting
- node-level routing
- one-hop relay
- route repair
```

The Heltec should never store private keys or plaintext messages.

### 1.3 Validate Vertically

A feature is not considered done until it works through this path:

```text
Go client
-> Heltec local API
-> Heltec TX queue/mailbox
-> LoRa
-> receiving Heltec
-> recipient mailbox
-> recipient Go client
-> visible status
```

### 1.4 Keep Routing Bounded

Supported:

```text
- direct route
- one-hop relay route
- bounded ROUTE_REQ/ROUTE_REPLY discovery
- dynamic ETX selection across direct and one-relay candidates
- one-hop route repair through another fresh candidate
```

Deferred:

```text
- multi-hop beyond one relay
- large-scale mesh
- global route optimization
- per-link adaptive spreading factor and ETT scoring
- many-user routing
```

### 1.5 Document Evidence While Building

During development, keep notes for:

```text
- radio configuration
- packet size
- message latency
- retry count
- route used
- route repair time
- queue delivery result
- RSSI/SNR
- failure reason
```

These notes become the final report’s evaluation content.

---

## 2. Phase Overview

| Phase | Name | Main Outcome |
|---:|---|---|
| 0 | Hardware Bring-Up And Raw LoRa Validation | Heltec boards can exchange raw packets and report radio metrics |
| 1 | Wi-Fi AP And Local API | Native Go client can connect to Heltec and send/pull packet blobs |
| 2 | Identity, E2EE, And Direct Messaging | Two clients exchange encrypted messages through two Heltec nodes |
| 3 | Mailbox, ACK, And Offline Queue | Persistent node queue, autonomous retry, destination mailbox, and client status synchronization work |
| 4 | Two Users Per Node | Two native clients share one Heltec node under low traffic |
| 5 | One-Hop Relay | A message reaches destination through one relay node |
| 6 | Route Repair | A failed relay path is replaced by an alternate one-hop path |
| 7 | Evaluation And Demo Hardening | Measured, repeatable final demo is ready |

### 2.1 Minimum Acceptance Thresholds

These are demo gates, not production guarantees.

| Phase | Minimum threshold |
|---:|---|
| 0 | PDR >= 90% over 100 raw packets at 2-meter indoor range; CAD/listen-before-talk or fallback backoff behavior tested |
| 1 | Go client can `POST /send`, `GET /pull`, and `GET /status` from Heltec AP |
| 2 | 20 direct encrypted messages delivered; Heltec logs show ciphertext only |
| 3 | authenticated DELIVERY_ACK works; queue survives client disconnect and node restart |
| 4 | two clients connected to one Heltec can send low-traffic messages sequentially |
| 5 | 20 one-hop relay attempts run; relay cannot decrypt payload |
| 6 | at least 5 route-repair attempts recorded with recovery time |
| 7 | final demo script succeeds in rehearsal at least 3 times |

---

## 3. Phase 0 - Hardware Bring-Up And Raw LoRa Validation

**Status:** Complete on 2026-07-21.

The phase verified the four Heltec boards, SX1262 radios, antennas, PlatformIO toolchain and 866 MHz radio profile. A reusable RadioLib transport was implemented with continuous interrupt-driven reception, CAD and bounded random backoff. Continuous reception replaced an unreliable short-window polling design discovered during hardware testing.

| Acceptance check | Verified result |
|---|---|
| All boards individually tested | A, B, C and Z transmitted and received successfully |
| C to Z, 100 packets | 100% PDR; 262.36 ms average RTT |
| Z to C, 100 packets | 100% PDR; 259.55 ms average RTT |
| Channel contention | CAD busy detected; 59 ms randomized backoff applied |
| Required minimum | Passed the 90% PDR threshold |

The verified transport is retained for later phases. The completed serial probe workflow was removed from the production firmware after its measurements were recorded in `actual_progress.md`.

---

## 4. Phase 1 - Wi-Fi AP And Local API

**Status:** Complete on 2026-07-21.

Nodes A and Z were flashed with the Phase 1 firmware and exposed independent
WPA2 access points. The native Go hardware test completed status, registration,
authenticated volatile send, and empty mailbox pull against both nodes. This
phase establishes only the local client-to-node boundary; accepted packets are
not yet durable and are not transmitted over LoRa.

| Acceptance check | Verified result |
|---|---|
| Node A local API | `MeshNode-1`; node ID 1; radio ready; hardware test passed |
| Node Z local API | `MeshNode-4`; node ID 4; radio ready; hardware test passed |
| Authentication | Unauthenticated pull rejected with HTTP 401 on both nodes |
| Local packet acceptance | Firmware logged opaque packet metadata for source nodes 1 and 4 |
| Bounds and error states | Oversize, malformed, sender mismatch, and queue-full paths passed portable host tests |
| Firmware coverage | All four node profiles compiled; A and Z were physically exercised for Phase 1 |

### 4.1 Goal

Make each Heltec act as a local access point and expose a minimal local packet API for native Go clients.

### 4.2 Entry Conditions

```text
- Phase 0 complete
- raw LoRa TX/RX works
- node_id assigned for each board
```

### 4.3 Heltec Firmware Tasks

```text
- start Wi-Fi AP mode
- expose local HTTP server
- implement POST /register
- implement POST /send
- implement GET /pull?user_hash=...
- implement GET /status
- maintain small connected-client registry
- return clear error states
- avoid long blocking HTTP handlers
```

Recommended status values:

```text
packet_accepted
queue_full
pending
radio_sent
radio_failed
received_packets
route_unavailable
error
```

### 4.4 Go Client Tasks

```text
- connect the existing desktop GUI to the node API
- configure Heltec URL
- register user_hash with Heltec
- submit raw packet blob
- pull packet blobs
- show Heltec status
- show basic connection errors
```

### 4.5 Tests

```text
- one Go client connects to Node A AP
- Go client registers successfully
- Go client POSTs a packet blob
- Go client pulls empty mailbox
- same flow is repeated against a second physical node
- Heltec rejects oversized packet
- Heltec returns queue_full when configured test queue is full
```

### 4.6 Phase 1 Exit Condition

Phase 1 is complete when a native Go client can reliably communicate with a Heltec node over Wi-Fi AP using the local API without involving LoRa message semantics yet.

---

## 5. Phase 2 - Identity, E2EE, And Direct Messaging

**Status:** Complete on 2026-07-22.

The physical acceptance run used logical Node A (node ID 1) and logical Node Z
(node ID 4). Twenty A-to-Z messages were received and decrypted in bounded
batches, and one reverse Z-to-A message was received. Serial logs contained
only message IDs, node IDs, packet lengths, timing, RSSI and SNR—not the unique
plaintext marker used for the log check.

| Acceptance check | Verified result |
|---|---|
| Direct A to Z | 20/20 messages received and decrypted in batches of five |
| Reverse Z to A | 1/1 message received and decrypted |
| Recipient isolation | Unrelated registered identity pulled 0 packets while the five-packet inbox remained intact; wrong-recipient HPKE test passed |
| Message bound | A 101-byte body was rejected before node submission; node queue depths remained unchanged |
| Volatile boundary | Node Z inbox changed from 1 packet before reset to 0 after confirmed hard reset |
| Radio evidence | 112-120 byte packets; 208-218 ms TX; RSSI -15 to -19 dBm; SNR 11.8-13.8 dB |

The current Phase 2 implementation deliberately uses bounded RAM queues. It
proves direct encrypted transport before Phase 3 adds LittleFS custody,
automatic retries, and acknowledgements. `accepted_volatile` means RAM
acceptance only and must not be interpreted as delivery.

### 5.1 Goal

Make two native Go clients exchange encrypted short messages through two Heltec nodes over LoRa.

### 5.2 Entry Conditions

```text
- Phase 1 complete
- local API stable enough for repeated tests
- raw LoRa transport verified on physical hardware
```

### 5.3 Go Client Identity Tasks

```text
- generate user identity key pair
- derive user_hash
- store local profile
- store known contacts
- show the current user and node in the desktop GUI
- use separate client profiles for the Node A and Node Z users
```

### 5.4 Crypto Tasks

Use a documented design, not ad-hoc encryption.

Prototype direction:

```text
- use maintained Go crypto libraries
- use authenticated encryption
- sign or authenticate sender metadata
- include packet envelope fields as associated data where needed
- keep crypto overhead visible in metrics
```

### 5.5 Direct Message Flow

```text
1. Go Client A stores the plaintext and `waiting_for_node` state locally.
2. Client A builds a versioned envelope and authenticated HPKE ciphertext.
3. Client A submits a direct DATA packet to Heltec A.
4. Heltec A validates and accepts the packet into a bounded RAM queue, then the
   client records `queued_on_node` without claiming delivery.
5. Heltec A uses CAD/backoff and transmits the opaque packet to Heltec Z.
6. Heltec Z validates it and holds it in a recipient-separated RAM inbox.
7. Client Z explicitly uses **Check messages**, then pulls, decrypts, replay
   checks, persists, and displays the message.
```

### 5.6 Packet Budget Tasks

Before sending encrypted DATA packets:

```text
- implement the shared packet type constants from project_flow.md
- calculate outer envelope size
- calculate crypto overhead
- calculate remaining message size
- reject oversized messages before radio TX
- log final packet size
```

Initial target:

```text
application packet limit: 220 bytes
outer header: 44 bytes
authenticated HPKE overhead: 48 bytes
inner text header: 12 bytes
maximum UTF-8 message body: 100 bytes
maximum current DATA packet: 204 bytes
```

### 5.7 Tests

```text
- send 20 direct encrypted messages from the Node A profile to the Node Z profile
- pull in batches small enough to stay below the eight-packet RAM inbox bound
- send one reverse Node Z to Node A message
- verify Heltec logs do not show plaintext
- verify wrong recipient cannot decrypt
- verify a 101-byte message is rejected before LoRa TX
- reset the destination node and demonstrate that queued Phase 2 inbox data is lost
- record packet size, radio timing, RSSI, and SNR
```

### 5.8 Phase 2 Exit Condition

Phase 2 is complete when direct encrypted messaging works repeatedly between two Go clients through two Heltec nodes and the Heltec nodes only handle ciphertext.

---

## 6. Phase 3 - Mailbox, ACK, And Offline Queue

**Status:** Complete on 2026-07-22 after A/Z physical acceptance.

The implemented design uses a bounded, versioned LittleFS snapshot rather than
one file per message. Retry deadlines are monotonic within a boot; after a
restart, pending records become immediately eligible while the persisted
attempt count remains. This avoids pretending that an offline ESP32 has a
trusted wall clock.

### 6.1 Goal

Add a persistent sender-node delivery queue, destination mailbox behavior, authenticated DELIVERY_ACK, and visible delivery state in the native client.

### 6.2 Entry Conditions

```text
- Phase 2 complete
- direct encrypted packet delivery works
- packet size is within safe target
```

### 6.3 Heltec Queue And Mailbox Tasks

```text
- allocate bounded LittleFS storage for queue and mailbox records
- store the complete encrypted packet before returning packet_accepted
- record message_id, destination, fast-retry count, cumulative powered retry time, next retry time, expiry, and state
- write through a temporary file and rename only after a successful write
- rebuild the in-memory queue index from LittleFS after restart
- retry pending packets with eight fast exponential attempts, then five-minute intervals with jitter
- expire only after five cumulative powered hours; time without node power does not consume the retry window
- keep sender queue processing active without a connected client
- store destination mailbox packets by recipient_user_hash
- enforce total queue, per-user mailbox, retry, and expiry limits
- reject new packets with queue_full instead of silently dropping them
- retain expired DATA status until the authenticated sender client persists it, then remove the ciphertext safely
- retain a transport-only DELIVERY_ACK for the same five-hour powered retry window, then remove it
```

### 6.4 Go Client History And Status Tasks

```text
- store local chat history and the message_id assigned to each outbound message
- track visible states: submitting, queued_on_node, transmitting, waiting_ack, delivered, failed, expired
- update local state from the Heltec status API
- synchronize missed queue and acknowledgement updates after reconnecting
- keep a local history record without duplicating the node's radio retry scheduler
- show delivery state in the desktop GUI
```

### 6.5 ACK Tasks

```text
- use CUSTODY_ACK for durable node-to-node custody
- keep CUSTODY_ACK separate from final user delivery evidence
- generate DELIVERY_ACK only from recipient Go client
- authenticate DELIVERY_ACK
- verify DELIVERY_ACK on sender Go client
- allow the sender node to match the acknowledgement to its queued message_id
- retain acknowledgement status until the sender client reconnects
- prevent ACK packets from triggering ACK packets
- acknowledge observed terminal outbox states so expired records cannot consume queue capacity forever
```

### 6.6 Offline Test Flow

```text
1. Client Z disconnects from Heltec Z.
2. Client A encrypts a message and submits it to Heltec A.
3. Heltec A stores the encrypted packet and confirms queue acceptance.
4. Client A may disconnect while Heltec A continues route checks and retries.
5. Heltec Z stores the packet in Z's mailbox when it reaches the destination.
6. Client Z reconnects, pulls the packet, decrypts it, and returns authenticated DELIVERY_ACK.
7. Heltec A removes the packet from its active retry queue after the valid acknowledgement arrives.
8. Client A synchronizes the final delivery state when it is connected again.
```

### 6.7 Tests

```text
- recipient disconnected delivery test
- sender disconnected automatic-retry test
- sender queue restart-recovery test
- five-hour powered retry expiry test
- restart continuation and version-1 snapshot migration tests
- queue_full rejection test
- authenticated DELIVERY_ACK verification test
- forged/invalid DELIVERY_ACK rejection test
- node retry after route_unavailable test
- per-user mailbox separation test
```

### 6.8 Phase 3 Exit Condition

Phase 3 is complete when the sender node can restore and retry queued ciphertext without a connected client, the destination mailbox survives a restart, and final delivery is accepted only after authenticated DELIVERY_ACK.

Physical A/Z acceptance met this condition. `P3-RESTART-01` survived a hard
reset of destination Node Z before client pull. `P3-RETRY-AFTER-RESTART`
resumed under the same message ID after sender Node A rebooted and subsequently
reached `Delivered` through an authenticated DELIVERY_ACK. The earlier
eight-attempt expiry observation validated terminal cleanup but proved too
short for practical offline use. Firmware now preserves the fast attempts,
continues at five-minute intervals, and expires only after five cumulative
powered hours. Host tests deterministically cover the full window and restart
accounting; a short physical test only needs to confirm retrying continues past
the former eight-attempt boundary.

---

## 7. Phase 4 - Two Users Per Node

**Status:** Complete; two-laptop physical acceptance passed on 2026-07-22.

The firmware already has a two-client registry, sender-owned outbox access,
recipient-separated inbox access, and one serialized radio queue. The desktop
client now displays its profile name and full user hash. Host tests cover
session replacement, registry capacity, two-user submission ordering, profile
identity separation, and protection against cross-user inbox removal.

### 7.1 Goal

Demonstrate that one Heltec node can serve up to two nearby native Go clients under low traffic.

### 7.2 Entry Conditions

```text
- Phase 3 complete
- client registration and mailbox are stable
- low-traffic direct messaging works
```

### 7.3 Firmware Tasks

```text
- allow up to 2 active client registrations
- reject or replace stale sessions cleanly
- keep mailbox separated by user_hash
- serialize LoRa TX queue
- expose connected client count in status
```

### 7.4 Go Client Tasks

```text
- run two clients with separate profiles
- register separate user_hash values
- show current identity clearly
- avoid shared private key or profile confusion
```

### 7.5 Test Topology

```text
Node A:
- Client A1
- Client A2

Node Z:
- Client Z1
- Client Z2
```

### 7.6 Tests

```text
- A1 sends to Z1
- A2 sends to Z2
- A1 and A2 submit messages close together
- Heltec serializes LoRa packets
- Z1 does not receive Z2's packet
- Z2 does not receive Z1's packet
- delivery states remain correct
```

### 7.7 Phase 4 Exit Condition

Phase 4 is complete when two clients can share one Heltec node under low traffic without mailbox confusion or plaintext exposure.

Physical acceptance met this condition using one Windows client through Node A
and two independent Linux client profiles sharing Node Z. Node Z registered both
user hashes simultaneously. Distinct bidirectional messages reached only their
intended client profile; neither Linux user received the other user's packet,
and the corresponding delivery states completed normally. This verifies the
two-user-per-node boundary without claiming that two users on both nodes were
physically exercised at the same time.

---

## 8. Phase 5 - One-Hop Relay

### 8.1 Goal

Deliver an encrypted message through one relay node while keeping the relay unable to read the inner message.

### 8.2 Entry Conditions

```text
- Phase 4 complete
- at least 3 Heltec nodes operational
- duplicate detection exists
- TTL field exists
```

### 8.3 Routing Tasks

```text
- maintain small route table
- maintain neighbor cache using small HELLO packets
- collect transmission and acknowledgement counts for link ETX
- request one-relay candidates only when no fresh route is cached
- score the direct path and complete source-relay-destination paths
- retain the current route unless another path passes the switching margin
- support direct route
- support one-hop relay route
- decrement TTL on forward
- drop packet when TTL reaches 0
- suppress duplicates using message_id and source_node_id
```

### 8.4 Relay Flow

```text
1. Client A1 encrypts message for Client B1.
2. Heltec A selects Node C after comparing the available path ETX values.
3. Node A sends packet to Node C.
4. Node C reads only the outer envelope; no local user needs to be connected.
5. Node C forwards packet to Node B.
6. Node B stores packet for B1.
7. Client B1 pulls and decrypts.
8. DELIVERY_ACK travels back to A1.
```

### 8.5 Tests

```text
- 20 relay attempts A -> C -> B
- repeat relay delivery with no client connected to Node C
- relay log shows no plaintext
- duplicate packet is ignored
- TTL prevents loop
- DELIVERY_ACK reaches sender
- latency and retry count recorded
```

### 8.6 Phase 5 Exit Condition

Phase 5 is complete when one-hop relay delivery works repeatedly and relay confidentiality is visible in logs.

---

## 9. Phase 6 - Route Repair

### 9.1 Goal

Recover delivery when the selected route fails and another fresh one-hop candidate exists.

### 9.2 Entry Conditions

```text
- Phase 5 complete
- 4 Heltec nodes operational
- route table supports route state
- retry/timeout behavior exists
```

### 9.3 Route State Model

Use small route states:

```text
VALID
DEGRADED
INVALID
DISCOVERING
```

Suggested route entry:

```text
destination_node_id
next_hop_node_id
hop_count
route_state
transmission_count
acknowledgement_count
path_etx
last_rssi
last_snr
last_success_time
failure_count
```

### 9.4 Repair Flow

```text
Selected route:
Node A -> Node C -> Node B, chosen from the current ETX observations

Failure:
Node C is powered off or made unreachable.

Repair:
Node A marks route degraded/invalid.
Node A scores the remaining fresh candidates.

Recovered route:
Node A -> Node Z -> Node B
```

### 9.5 Failure Detection

Failure can be detected by:

```text
- timeout
- NACK
- retry exhaustion
- repeated missed ACK
- neighbor expiry
```

Do not treat every single missing optional HOP_ACK as final delivery failure.

### 9.6 Tests

```text
- run at least 5 route repair attempts
- present two valid relay candidates and confirm the lower-ETX path is selected
- change the observations and confirm selection changes without hardcoded relay order
- record old route and new route
- record failure detection time
- record recovery time
- confirm message remains encrypted through relay
- confirm sender-node queued retry if no alternate route exists
```

### 9.7 Phase 6 Exit Condition

Phase 6 is complete when the system dynamically selects the lowest-ETX valid path, repairs delivery through another one-hop candidate after failure, and records recovery time.

---

## 10. Phase 7 - Evaluation And Demo Hardening

### 10.1 Goal

Make the final demo repeatable and collect enough quantitative evidence for the report.

### 10.2 Entry Conditions

```text
- Phase 6 complete
- demo hardware set is identified
- Go client can display metrics
- firmware can log radio status
```

### 10.3 Required Evaluation Metrics

Collect:

```text
- packet delivery result
- end-to-end latency
- direct delivery success
- relay delivery success
- route repair time
- retry count
- queued delivery result
- encrypted packet size
- RSSI/SNR
- route used
- mailbox full/reject events if observed
```

### 10.4 Minimum Test Scenarios

```text
Scenario 1:
Direct encrypted message A1 -> B1

Scenario 2:
Two clients share one node: A1/A2 -> B1/B2

Scenario 3:
One-hop relay: Node A -> Node C -> Node B

Scenario 4:
Dynamic route repair: the selected relay fails and the next lowest-ETX valid path is used

Scenario 5:
No route exists, sender Heltec keeps ciphertext pending and retries autonomously

Scenario 6:
Recipient offline, destination Heltec mailbox retains the encrypted packet until reconnection

Scenario 7:
Invalid DELIVERY_ACK is rejected
```

### 10.5 Demo Hardening Checklist

```text
- label all nodes physically
- fix node IDs
- fix radio configuration
- prepare known test profiles
- prepare expected route table
- rehearse demo in same room/layout
- keep USB serial logs available
- keep screenshots or logs of metrics
- prepare fallback direct-message demo
```

### 10.6 Final Deliverables

```text
- working firmware
- native Go/Fyne desktop client
- demo script
- measured results table
- screenshots/logs
- final report sections
- known limitations list
```

### 10.7 Phase 7 Exit Condition

Phase 7 is complete when the full demo succeeds at least three times with the same hardware setup and the measured results are ready for the report.

---

## 11. Cross-Phase Gates

### 11.1 Packet Budget Gate

No new LoRa packet type should be accepted without estimating encoded size.

### 11.2 Security Gate

No plaintext message content should appear in Heltec logs, relay logs, or LoRa payload dumps.

### 11.3 Scope Gate

Do not add features that risk the core demo:

```text
- voice
- file transfer
- many users per node
- mobile app
- unrestricted multi-hop
- complex GUI
- production-grade routing
```

### 11.4 Demo Gate

Every final feature must be visible in the demo or measurable in logs. If a feature cannot be shown, measured, or explained clearly, it should not consume core development time.

---

## 12. Immediate Next Checklist

```text
1. Confirm exact Heltec frequency variant.
2. Flash one Heltec board and print firmware version.
3. Bring up raw LoRa TX/RX between two boards.
4. Record radio configuration and RSSI/SNR.
5. Connect the desktop GUI to the local node API.
6. Bring up Heltec Wi-Fi AP and /status endpoint.
7. Connect Go client to Heltec AP.
8. Send a raw packet blob through local API.
```
