# Secure Offline-First LoRa Mesh Communication System
## Project Flow And Architecture Reference

> **Status:** Draft v7 - Authenticated HPKE architecture  
> **Team:** 3 members  
> **Hardware target:** 4x Heltec WiFi LoRa 32 V3 i.e. ESP32-S3 + SX1262  
> **Client target:** Native Go desktop GUI client  
> **Firmware target:** C/C++ using Arduino framework first, ESP-IDF if needed  
> **Primary demo target:** Multiple native clients sharing Heltec LoRa nodes without internet or external gateway hardware  

---

## 1. Core Thesis

This project builds a secure offline-first LoRa communication system where nearby users can exchange short encrypted text/event messages without internet, cellular service, LoRaWAN gateways, or an external laptop/Raspberry Pi gateway.

The system uses a **Client-Assisted Smart Heltec Hub Architecture**:

```text
Native Go client = user identity, E2EE, contact trust, chat history, delivery display
Heltec node      = Wi-Fi AP, persistent encrypted queues, automatic retry, LoRa routing
LoRa             = slow, half-duplex, long-range offline transport
```

The main contribution is not generic wireless relaying. The contribution is a bounded LoRa-constrained secure messaging prototype with user-level E2EE, persistent store-and-forward delivery on the nodes, direct and one-hop relay communication, and route repair when an alternate one-hop path exists.

---

## 2. Development Principles

### 2.1 Protocol First, Then Radio Validation

The packet format, endpoint identity model, encryption boundary, and Go/C++ codec compatibility can be developed before the hardware arrives. These parts must remain small and testable, but software tests cannot be presented as evidence of radio delivery.

Once the Heltec hardware is available, LoRa behavior must be measured early. Packet airtime, retry timing, acknowledgements, queue scheduling, RSSI/SNR, and delivery reliability must be validated on the real nodes. The initial application packet limit is 220 bytes and may be revised from measured evidence.

### 2.2 Build In Vertical Slices

A useful feature should pass through the full path:

```text
Go desktop client
-> local HTTP API
-> Heltec mailbox/TX queue
-> LoRa packet
-> receiving Heltec
-> recipient mailbox
-> recipient Go client
-> visible result
```

Avoid building crypto, routing, firmware, and UI as disconnected modules for too long.

### 2.3 Keep Heltec Smart But Bounded

The Heltec node is no longer a dumb radio bridge. It is a lightweight local packet hub. However, it must stay bounded:

```text
Allowed on Heltec:
- Wi-Fi AP
- simple local packet API
- small client registry
- bounded persistent encrypted delivery queue
- bounded encrypted recipient mailbox
- automatic retry and expiry scheduling
- LoRa TX/RX
- node-level routing
- one-hop relay
- route repair

Not allowed on Heltec:
- private user keys
- plaintext message storage
- heavy cryptography
- full chat history
- complex user accounts
- unlimited database behavior
```

### 2.4 Measure Before Claiming

The final report should use measured evidence:

```text
- packet delivery result
- end-to-end latency
- route used
- route repair time
- retry count
- queue state
- DELIVERY_ACK verification result
- RSSI/SNR
- encrypted packet size
```

### 2.5 Keep Claims Bounded

The prototype is a small bounded LoRa messaging system. It should not claim unrestricted large-scale mesh networking, production emergency reliability, full metadata privacy, or high-throughput chat behavior.

---

## 3. Scope Boundary

### Core Deliverables

The final prototype should support:

```text
- 4 Heltec WiFi LoRa 32 V3 nodes
- native Go desktop GUI client
- 1 user per Heltec node first
- up to 2 users per Heltec node for demo
- Heltec Wi-Fi AP mode
- simple local HTTP packet API
- client-side authenticated HPKE encryption
- short text/event messages
- persistent encrypted delivery queue on the sender Heltec
- encrypted mailbox on the destination Heltec for an offline client
- automatic node-side retry after packet acceptance
- local chat history and delivery-status display on the native client
- authenticated DELIVERY_ACK
- direct node-to-node delivery
- one-hop relay delivery
- route repair through alternate one-hop path
- RSSI/SNR and delivery metrics
```

### Explicit Non-Goals

The project should not claim:

```text
- voice, video, image, or file transfer
- large-scale mesh networking
- unrestricted multi-hop routing
- many users per node
- production emergency certification
- full LoRaWAN replacement
- mobile app as the first target
- blockchain
- full W3C SSI implementation
- full metadata privacy
```

---

## 4. System Architecture

Each local communication point is a Heltec smart hub shared by one or two nearby native Go clients.

```text
User Laptop A1              User Laptop A2
- Go GUI client             - Go GUI client
- identity keys             - identity keys
- E2EE                      - E2EE
- local history             - local history
- delivery status           - delivery status
        \                   /
         \ Wi-Fi to Heltec AP
          v
    Heltec Node A
    - Wi-Fi AP
    - local HTTP packet API
    - small client registry
    - encrypted recipient mailbox
    - persistent encrypted TX queue
    - automatic retry scheduler
    - direct + one-hop routing
    - route repair
    - LoRa TX/RX
    - RSSI/SNR metrics
          |
          | LoRa
          v
    Heltec Node B
    - Wi-Fi AP
    - local HTTP packet API
    - encrypted recipient mailbox
    - persistent encrypted TX queue
    - direct + one-hop routing
    - LoRa TX/RX
          ^
         / \
        /   \
User Laptop B1           User Laptop B2
```

### Responsibility Split

Native Go client responsibilities:

```text
- user identity
- private/public key pair
- contact trust list
- end-to-end encryption before sending
- decryption after receiving
- local chat history
- local message record
- delivery-state display
- node status synchronization
- GUI display and metrics
```

Heltec ESP32-S3 responsibilities:

```text
- Wi-Fi Access Point mode
- simple local HTTP API
- small connected-client registry
- bounded persistent encrypted TX queue
- automatic retry and expiry scheduler
- bounded encrypted recipient mailbox
- LoRa TX/RX
- CAD/listen-before-talk
- RSSI/SNR reporting
- radio error reporting
- duplicate packet detection
- ACK forwarding
- direct node-level routing
- one-hop relay forwarding
- bounded route discovery using HELLO, ROUTE_REQ, and ROUTE_REPLY packets
- dynamic ETX scoring for direct and one-relay paths
- route repair using fresh measured candidates
```

The Heltec must not handle plaintext messages, private user keys, full chat history, heavy cryptography, complex accounts, or unlimited storage. A powered and configured Heltec may continue queue processing or one-hop relay forwarding without a user connected to it.

---

## 5. Identity And Security Model

User identity and node identity are separate.

```text
User identity:
hemanta@nodeA -> sachin@nodeB

Node routing identity:
nodeA -> nodeB
```

LoRa routing cares about destination nodes. The encrypted message payload cares about destination users.

Each client owns a long-term X25519 identity. Its QR contact card carries the public key and a compact user hash, while the private key remains in the local client profile. Importing the QR establishes the trusted contact needed for authenticated pairwise encryption. Friendly contact names are local aliases stored by the client and are never sent to a node.

Each DATA packet and end-user DELIVERY_ACK uses single-shot authenticated Hybrid Public Key Encryption (HPKE Auth mode). The selected suite is DHKEM(X25519, HKDF-SHA-256), HKDF-SHA-256, and ChaCha20-Poly1305. A fresh ephemeral X25519 encapsulation is created for every protected packet. The receiver uses `sender_user_hash` to select the trusted sender public key imported from the QR contact card, allowing HPKE Auth mode to provide sender authentication without a separate digital signature.

The Go client must use a pinned, reviewed HPKE library implementation and validate the selected suite against published test vectors. Project code may define the wire encoding, context labels, replay rules, and application errors, but it must not reimplement the HPKE KEM, KDF, or AEAD construction. Heltec firmware does not perform HPKE operations and treats the protected payload as opaque bytes.

The HPKE setup `info` value binds the protocol version, packet purpose, sender hash, and recipient hash to the encryption context. Immutable envelope fields such as the message ID, source and destination nodes, sender and recipient hashes, and payload length are supplied as associated data. Mutable hop fields such as next-hop node, TTL, and relay-status flags are excluded because relay nodes must update them during forwarding. The encapsulated X25519 public key is carried with the ciphertext, while the ChaCha20-Poly1305 nonce is derived by the HPKE context and is not transmitted as a separate field.

This construction provides message confidentiality and sender authentication against parties that do not hold an endpoint private key. It does not provide replay protection by itself, so the client must reject duplicate `(sender_user_hash, message_id)` pairs and apply sequence checks without assuming in-order LoRa delivery. HPKE also does not provide forward secrecy after compromise of the recipient's long-term private key. A session ratchet remains future work rather than being mixed into the first interoperable packet format.

Each native Go client registers only minimal local-delivery metadata with the Heltec:

```text
user_hash
client_session_id
pairing_credential_hash
last_seen_time
```

The Heltec uses this registry for local API access and mailbox delivery, not for message decryption. A user hash alone is not sufficient authorization to remove mailbox entries. The exact local pairing interaction will be validated on the hardware, but the API must require a node-issued credential or an equivalent proof before accepting destructive mailbox operations.

### E2EE Boundary

```text
Sender Go client creates an authenticated HPKE packet
Heltec nodes forward/store ciphertext
Recipient Go client authenticates the sender and decrypts
```

Relay nodes and destination Heltec nodes must not read final message content.

Configured nodes are trusted to follow the bounded transport and custody rules, but they are not trusted with plaintext or user private keys. End-to-end encryption cannot prevent a compromised node from dropping or delaying packets. This availability threat is measured and reported rather than hidden by the security claim.

### Metadata Boundary

E2EE protects content, not all metadata. Heltec nodes may see:

```text
source_node_id
destination_node_id
next_hop_node_id
ttl
message_id
sender_user_hash
recipient_user_hash
payload_length
```

This is acceptable for the prototype because routing, mailbox placement, duplicate detection, ACK handling, and route repair require some metadata.

---

## 6. Packet And Queue Model

Use a two-layer packet model.

Packet type codes are fixed for both firmware and Go client implementations:

| Packet type | Code | Purpose |
|---|---:|---|
| DATA | `0x01` | Encrypted user message or event payload |
| HELLO | `0x02` | Small neighbor announcement |
| ROUTE_REQ | `0x03` | Bounded request for a direct or one-relay path to a destination node |
| ROUTE_REPLY | `0x04` | Candidate response carrying the relay's recent destination-link observation |
| HOP_ACK | `0x05` | Optional local hop acknowledgement |
| DELIVERY_ACK | `0x06` | Authenticated end-user delivery acknowledgement |
| NACK | `0x07` | Route, queue, or packet failure notice |
| CUSTODY_ACK | `0x08` | Destination-node confirmation that the encrypted packet was stored safely |

Outer envelope, readable by Heltec:

```text
protocol_version
packet_type
flags
source_node_id
destination_node_id
next_hop_node_id
ttl
message_id
sender_user_hash
recipient_user_hash
payload_length
encrypted_payload
```

Inner payload, readable only by destination Go client:

```text
inner_version
message_sequence
timestamp
content_type
content_length
message_text_or_event
```

Protected payload carried after the outer header:

```text
hpke_encapsulated_key
hpke_ciphertext_and_tag
```

The sender and recipient hashes remain in the outer header because the receiving client must select the correct trusted contact key before HPKE authentication and decryption. Endpoint-associated data authenticates the immutable envelope fields, while next-hop, TTL, and relay-status fields remain mutable for bounded forwarding. A relay still cannot alter endpoint identities, destination, message ID, payload length, or ciphertext without causing verification to fail. The 32-byte encapsulated key and 16-byte ChaCha20-Poly1305 tag are protocol overhead; the HPKE-derived nonce is not transmitted separately.

### Queue Model

Use two bounded node-side stores and one client-side history record:

```text
Sender Heltec delivery queue:
- stores complete encrypted packet blobs in LittleFS
- tracks destination, retry count, next retry time, expiry, and state
- retries without requiring the sender client to remain connected
- stops route-level retransmission after destination custody acknowledgement
- removes an active packet after custody confirmation, explicit cancellation, or expiry
- retains a compact final-status record for later client synchronization

Destination Heltec mailbox:
- stores ciphertext when the receiving client is offline
- separates packets by recipient_user_hash
- deletes a packet only after authenticated client retrieval acknowledgement
- uses fixed total and per-user limits

Native client history:
- stores chat history and the last known delivery state
- synchronizes status with the local node after reconnecting
- does not schedule LoRa retries after the node accepts the packet
```

The sender node confirms packet acceptance only after the encrypted record has been stored successfully. If no route exists, the node keeps the packet pending and retries later. If the destination node is reachable but the receiving client is disconnected, that node stores the ciphertext in its mailbox and returns a custody acknowledgement. This stops unnecessary route retransmission while keeping final user-visible delivery separate. The ciphertext remains in the destination mailbox until client retrieval acknowledgement or expiry.

---

## 7. Routing And Route Repair

The routing model is bounded and node-level.

Supported:

```text
- direct node-to-node delivery
- one-hop relay delivery
- bounded dynamic discovery of direct and one-relay candidates
- ETX path scoring from transmission and acknowledgement observations
- cached route selection with freshness and switching hysteresis
- dynamic one-hop route repair when the selected path fails
- TTL-based loop prevention
- duplicate detection
- small HELLO packets for neighbor cache
```

Not supported in the main prototype:

```text
- unrestricted dynamic mesh
- multi-hop beyond one relay
- global optimal route computation
- AODV/OLSR compatibility claims
- per-link adaptive spreading factor and ETT scoring in the first working version
```

For a link from node (x) to node (y), the initial implementation estimates expected transmission count from recent acknowledged attempts:

```text
ETX(x,y) = transmission_attempts / acknowledged_attempts
```

All nodes initially use the same spreading factor, bandwidth, and coding rate. The direct and one-relay costs are therefore:

```text
Direct:       C(A,B)   = ETX(A,B)
Via relay R: C(A,R,B) = ETX(A,R) + ETX(R,B)
```

Node A compares its direct observation with replies from eligible relays. A relay replies only when it has a fresh direct observation for the destination. The lowest-cost valid path is selected; equal scores use the lower next-hop node ID so the result is deterministic. A cached route is retained unless another candidate improves the score by a configured switching margin.

If the selected relay becomes stale or fails after bounded retries, Node A removes that path from the valid set and immediately scores the remaining cached candidates. A new ROUTE_REQ is broadcast only when no fresh candidate remains. This is still one-relay routing because every selected path contains at most one intermediate node. RSSI and SNR support cold-start validation and diagnostics, but successful transmission and acknowledgement history determine the steady-state ETX score.

---

## 8. ACK And Delivery State

Use three acknowledgement meanings:

```text
HOP_ACK:
- optional
- generated by Heltec
- confirms local LoRa hop behavior only

CUSTODY_ACK:
- generated by the destination Heltec after durable packet storage
- allows the sender Heltec to stop route-level retransmission
- does not mean that the receiving user has read or decrypted the message

DELIVERY_ACK:
- generated by recipient Go client
- protected using the endpoint authenticated-encryption context
- forwarded by Heltec like any other packet
- verified by sender Go client
```

The sender Heltec owns transport states such as queued, transmitting, waiting for custody acknowledgement, retry due, transferred, and expired. Final user-visible delivery is accepted only after the sender client verifies the endpoint-protected DELIVERY_ACK. If the sender client is disconnected, its node retains the latest transport status and any returned delivery acknowledgement for synchronization after reconnection.

---

## 9. Hardware Limits And Packet Budget

Working assumptions for Heltec WiFi LoRa 32 V3:

```text
LoRa transceiver:
- SX1262

Frequency variants:
- 470-510 MHz
- 863-928 MHz

Initial project operating band:
- 865-868 MHz, subject to final configuration and regulatory verification

Maximum LoRa payload:
- up to 255 bytes in the normal SX1262 packet-length field

Initial application packet limit:
- 220 bytes

LoRa bitrate:
- up to 62.5 kbps theoretical
- much lower effective throughput in real settings

Duplex:
- half-duplex

TX power:
- Heltec board rating about 21 +/- 1 dBm

Receive sensitivity:
- about -134 dBm at SF12, BW 125 kHz according to board-level rating
```

Initial DATA packet budget estimate:

```text
Application packet limit:      220 bytes
Planned outer header:          ~44 bytes
HPKE encapsulated key:           32 bytes
ChaCha20-Poly1305 tag:           16 bytes
Inner payload metadata:      ~15-20 bytes
Maximum message body:           100 bytes
Estimated total:            ~207-212 bytes
Remaining margin:              ~8-13 bytes
```

The 220-byte value is a network-wide starting limit chosen to carry authenticated HPKE overhead, compact inner metadata, and a 100-byte message without approaching the normal 255-byte radio maximum. It is not a claim that 220 bytes is optimal for every radio profile. Hardware evaluation should compare representative 160, 200, and 220-byte packets under the selected spreading factor, bandwidth, coding rate, and node placement. If 220-byte packets impose unacceptable airtime or delivery cost, the message-body limit should be reduced before weakening the security construction.

The planned 44-byte header assumes that an 8-byte sender hash is added to the current 36-byte layout. The exact budget must be generated from the implemented codec rather than maintained as an independent estimate. Go and C++ tests must agree on header size, maximum encoded size, field order, and shared binary test vectors.

Design rules:

```text
- HELLO packets must be small.
- ACK packets must be small.
- DATA packets must stay within the configured application limit.
- DELIVERY_ACK must be authenticated.
- CUSTODY_ACK packets must remain small and must not contain plaintext.
- route metadata should use compact node IDs and hashes.
```

---

## 10. System Maturity Overview

The project should move through working maturity levels instead of disconnected tasks:

| Step | Main Outcome | Evidence |
|---:|---|---|
| 0 | Client identity and authenticated HPKE packet round trip work | Two temporary client profiles seal, authenticate, and open the same packet |
| 1 | Go and C++ packet codecs agree | Shared binary vectors pass in client and firmware tests |
| 2 | Raw LoRa link works | Heltec A sends a bounded payload to Heltec B |
| 3 | Wi-Fi AP and local API work | Go client can submit and retrieve encrypted packets |
| 4 | Persistent queue, custody ACK, and mailbox work | Offline recipient receives a stored packet after reconnecting |
| 5 | Two users per node work | A1/A2 register with and share Node A under low traffic |
| 6 | One-hop relay works | `Node A -> Node C -> Node B` delivers ciphertext |
| 7 | Dynamic route repair works | The lowest-ETX valid path is selected and a failed relay is replaced by a fresh one-hop candidate |

`phase_flow.md` remains a planning reference, but hardware-dependent gates may be reordered when hardware availability blocks the original sequence.

---

## 11. Evaluation Plan

The final report should interpret results using quantitative evidence rather than only narrative description.

Key metrics:

```text
- packet delivery result
- end-to-end latency
- relay delivery success
- route repair time
- retry count
- queued delivery result
- encrypted packet size
- RSSI/SNR
- route used
- selected path ETX
- mailbox full/reject events if observed
```

Minimum demo evidence:

```text
- direct encrypted message delivered
- relay forwards ciphertext without decrypting
- two clients share one Heltec node under low traffic
- the node dynamically selects the lower-ETX direct or one-relay path
- route repair succeeds through another measured one-hop candidate
- sender node retains and retries a message when no route exists
- node retry continues after the sender client disconnects
- destination custody acknowledgement stops unnecessary route retransmission
- authenticated DELIVERY_ACK is verified by sender client
```

---

## 12. Future Work

Possible future improvements:

```text
- more than 2 users per node
- multi-hop routing beyond one relay
- airtime-weighted ETT scoring for links with different radio profiles
- scalable route discovery beyond the bounded one-relay candidate set
- forward-secret sessions or a compact session ratchet
- optional digital signatures where their additional packet cost is justified
- queue compaction and stronger flash-at-rest protection
- stronger encryption of local client history and queue metadata
- Android/mobile client
- event-stream/live update API
- BLE access
- GPS/location messages
- battery/solar monitoring
- external laptop/Raspberry Pi gateway mode
```

These should not be required for the first stable final-year prototype.
