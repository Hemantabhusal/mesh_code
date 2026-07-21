# Phase 2 Direct E2EE Design

## Objective

Prove repeated direct encrypted messaging between one client attached to Node A
and one client attached to Node Z. The two Heltec nodes transport opaque packet
bytes over LoRa and never receive plaintext or client private keys.

Phase 2 is a real hardware vertical slice. It does not implement persistent
custody, delivery acknowledgements, relaying, route repair, or multiple users
sharing a node.

## Verified Foundation

The current implementation already provides:

- persistent X25519 client identities and QR-based public-key exchange;
- authenticated HPKE using CIRCL v1.6.4 with X25519, HKDF-SHA-256, and
  ChaCha20-Poly1305;
- a fresh encapsulated key per protected message and 48 bytes of HPKE overhead;
- HPKE context and associated-data binding for immutable endpoint metadata;
- matching Go and C++ Version 2 packet codecs with a 44-byte header and
  220-byte packet limit;
- a physically verified Wi-Fi AP and authenticated local API on Nodes A and Z;
- a physically verified SX1262 transport with continuous receive, CAD, and
  bounded random backoff.

The missing work is integration: the GUI does not create encrypted packets,
firmware does not transmit accepted local packets, received packets are not
queued for a client, and `/v1/pull` always returns an empty mailbox.

## Phase Boundary

### Phase 2 RAM behavior

- Outbound and inbound packet storage is bounded and volatile.
- A reset or power loss may discard every queued packet.
- Local API acceptance remains `accepted_volatile`.
- Direct transmission may fail without a delivery acknowledgement.
- Pulling an inbox packet removes it without a persistent retrieval protocol.

### Deferred to Phase 3 LittleFS behavior

- write-before-accept persistent custody;
- restart-safe sender queue and destination mailbox;
- autonomous scheduled retries and expiry;
- custody and authenticated delivery acknowledgements;
- acknowledgement-protected mailbox deletion;
- client delivery-state synchronization after reconnection.

## Direct Topology And Configuration

- Node A has routing ID 1.
- Node Z has routing ID 4.
- Each node has one client identity during Phase 2 testing.
- DATA packets use TTL 1 and set next hop equal to destination.
- The source node ID comes from the connected node's `/v1/status` response.
- The destination node ID is explicit Phase 2 configuration through
  `MESH_DIRECT_PEER_NODE_ID`.

Node IDs remain separate from user identities. Contact QR cards will not carry
a node ID. A future routing or endpoint-resolution mechanism can replace the
direct peer configuration without changing identity keys or contact cards.

## Protected Message Format

The HPKE plaintext is a small versioned inner message:

| Field | Size |
|---|---:|
| inner version | 1 byte |
| content type | 1 byte |
| sender timestamp in Unix milliseconds | 8 bytes |
| body length | 2 bytes |
| UTF-8 message body | 0-100 bytes |

The body remains limited to 100 bytes. At the maximum body size, a DATA packet
uses 204 bytes:

```text
44-byte outer header
+ 48-byte HPKE overhead
+ 12-byte inner header
+ 100-byte message body
= 204 bytes
```

This leaves 16 bytes below the current 220-byte application limit. The random
16-byte outer message ID is the deduplication identity, so Phase 2 does not add
an ordered sequence counter.

## Cryptographic Processing

The sender client will:

1. Resolve the selected contact's trusted public key and user hash.
2. Use the persisted outgoing history ID as the packet message ID and construct
   the immutable outer header.
3. Encode the versioned inner message.
4. Derive HPKE `info` using `Header.EncryptionContext()`.
5. Derive AEAD associated data using `Header.AssociatedData()` with the known
   sealed-payload length.
6. Seal using authenticated HPKE and encode the final packet.

The recipient client will:

1. Decode and validate the outer packet.
2. Require DATA type, its own recipient hash, and its connected node ID.
3. Resolve the trusted sender public key from the sender hash.
4. reconstruct the same HPKE context and associated data;
5. authenticate and decrypt the payload;
6. validate the inner version, content type, length, and UTF-8 body;
7. reject duplicate `(sender_hash, message_id)` records;
8. store and display the incoming message.

Wrong keys, modified immutable headers, malformed payloads, and modified
ciphertext must fail closed. Mutable routing fields remain outside the endpoint
associated data as already implemented.

## Client Integration

The chat layer will gain a direct-message operation that coordinates history,
packet creation, HPKE, and the node API without moving cryptography into the
GUI.

For outgoing messages:

- validate and persist the plaintext locally first as `waiting_for_node`;
- build and submit the encrypted DATA packet;
- change the local state to `queued_on_node` only after HTTP 202;
- retain `waiting_for_node` and surface the error when submission fails;
- never display `sent` or `delivered` without a later acknowledgement phase.

For incoming messages:

- expose a manual **Check messages** action;
- pull bounded packet batches until the node reports an empty inbox;
- authenticate, decrypt, deduplicate, and store valid messages;
- report invalid packets without storing plaintext or crashing the polling flow.

The GUI will receive narrow service interfaces rather than directly assembling
packets. Background synchronization is deferred because a manual action is
more deterministic for the one-laptop Phase 2 test and avoids prematurely
building the Phase 3 synchronization subsystem.

## Firmware Integration

### Local outbound validation

Before an authenticated client packet enters the outbound RAM queue, firmware
will require:

- Version 2 DATA type;
- source node equal to the current physical node;
- destination is nonzero and differs from the current node;
- next-hop node equals destination node;
- TTL equal to 1;
- sender hash equal to the registered local user;
- declared payload length equal to the encoded length.

### Direct transmission

The main loop will drain outbound packets one at a time, reuse the Phase 0 CAD
and bounded-backoff behavior, transmit the complete opaque packet, log only
metadata, and always restore continuous reception. Phase 2 does not claim
custody: a failed volatile attempt is logged and may be dropped.

### Destination RAM inbox

On LoRa reception, firmware will validate the packet envelope and accept only a
DATA packet whose destination node is the current node. A separate bounded RAM
ring stores the complete opaque packet using its recipient hash. Full inboxes
reject new packets explicitly in logs rather than overwriting existing data.

Authenticated `/v1/pull` requests select packets using the user hash associated
with the bearer token. The HTTP response returns a bounded JSON batch of
hex-encoded packets, or HTTP 204 when none are available. Pulled records are
removed from RAM. Multiple-user behavior is not claimed or tested in this
phase, even though the existing registry remains bounded to two slots.

The Phase 1 bearer token remains local API authorization rather than strong
device pairing. Another participant with the AP password could re-register a
user hash and cause denial of service or retrieve ciphertext, but cannot decrypt
that ciphertext without the recipient private key. Pairing hardening and
multi-user isolation are not expanded inside this direct one-user-per-node
phase.

## One-Laptop Hardware Workflow

The existing use of `os.UserConfigDir` allows two identities without a code
change by using separate `XDG_CONFIG_HOME` values:

```bash
XDG_CONFIG_HOME=/home/hemanta/.config/mesh-phase2-a \
MESH_DIRECT_PEER_NODE_ID=4 make gui
```

```bash
XDG_CONFIG_HOME=/home/hemanta/.config/mesh-phase2-z \
MESH_DIRECT_PEER_NODE_ID=1 make gui
```

Both nodes remain powered by USB. The operator connects to `MeshNode-1`, sends
a bounded batch using the A profile, switches to `MeshNode-4`, opens the Z
profile, and checks messages. Batches are repeated until 20 messages have been
decrypted and stored. At least one reverse-direction message checks symmetry.

Manual Wi-Fi switching time is not reported as radio latency. Serial capture
from both USB devices may timestamp transmission and reception separately while
the laptop changes Wi-Fi networks.

## Verification

Host tests will cover:

- inner-message round trip, malformed lengths, invalid UTF-8, and size limits;
- complete packet seal/open using implemented header context and associated data;
- wrong sender, wrong recipient, modified header, and modified ciphertext;
- persistent duplicate rejection by sender hash and message ID;
- history state changes and incoming message insertion;
- firmware source/destination validation and bounded outbound/inbound queues;
- authenticated inbox separation and destructive volatile pull;
- Go client decoding of bounded pull batches;
- matching packet codec tests and Node A/Z firmware builds.

Physical acceptance will cover:

- 20 A-to-Z encrypted messages decrypted and stored successfully;
- at least one Z-to-A encrypted message;
- no plaintext in either Heltec serial log;
- oversized plaintext rejected before local API submission or radio TX;
- packet length, RSSI/SNR, and radio timing recorded;
- node reset demonstrated to clear the Phase 2 RAM inbox, confirming that no
  persistent-custody claim is being made.

## Exit Condition

Phase 2 is complete when 20 direct encrypted messages travel through the real
client-to-node API and LoRa link, the intended recipient authenticates and
decrypts them, and both Heltec nodes handle only opaque packets and visible
routing metadata. Persistence, acknowledgements, relays, and multiple clients
per node remain explicitly outside the completion claim.
