# Packet Format Version 2

Version 2 uses network byte order for multi-byte integers. A packet is limited to 220 bytes: a fixed 44-byte outer header followed by at most 176 bytes of payload. Packets are variable length and are not padded to the limit.

## Outer Header

| Offset | Size | Field |
|---:|---:|---|
| 0 | 1 | Protocol version (`0x02`) |
| 1 | 1 | Packet type |
| 2 | 1 | Flags |
| 3 | 1 | Time to live |
| 4 | 2 | Source node ID |
| 6 | 2 | Destination node ID |
| 8 | 2 | Next-hop node ID |
| 10 | 16 | Message ID |
| 26 | 8 | Sender user hash |
| 34 | 8 | Recipient user hash |
| 42 | 2 | Payload length |
| 44 | 0-176 | Payload |

Packet type values are shared by the Go and firmware implementations:

| Value | Type |
|---:|---|
| `0x01` | Data |
| `0x02` | Hello |
| `0x03` | Route request |
| `0x04` | Route reply |
| `0x05` | Hop acknowledgement |
| `0x06` | Delivery acknowledgement |
| `0x07` | Negative acknowledgement |
| `0x08` | Custody acknowledgement |
| `0x09` | Contact announce (nearby pairing) |
| `0x0a` | Contact accept (nearby pairing) |

## Routing Boundary

The next-hop, TTL, and relay-status fields may change at each hop. Route selection is bounded to a direct path or one intermediate relay. HELLO observations and route replies provide recent link measurements, while the firmware selector compares complete paths using expected transmission count. Relay identities are not assigned a permanent primary or backup order.

The initial shared radio profile gives every link the same nominal packet airtime, so ETX is sufficient for path comparison. Airtime-weighted ETT can replace the link cost later if nodes begin using different spreading factors or radio profiles.

## Endpoint Protection

The client protects DATA and end-user delivery acknowledgements with authenticated HPKE. The selected suite is DHKEM(X25519, HKDF-SHA-256), HKDF-SHA-256, and ChaCha20-Poly1305. Existing X25519 identities from QR contact cards are used as the sender authentication key and recipient encryption key.

The protected payload has this layout:

| Size | Field |
|---:|---|
| 32 bytes | HPKE encapsulated X25519 key |
| Variable | Ciphertext including the 16-byte Poly1305 tag |

The HPKE nonce is derived internally and is not transmitted. Total cryptographic overhead is 48 bytes, and every protected packet uses a fresh encapsulated key.

The HPKE setup context binds the protocol version, packet type, sender hash, and recipient hash. Associated data authenticates the version, packet type, source node, destination node, message ID, sender hash, recipient hash, and payload length.

Flags, TTL, and next-hop node are deliberately excluded from associated data because a relay may update them. Relays can therefore forward a packet without invalidating endpoint authentication, but changing an endpoint identity, destination, message ID, declared payload length, or ciphertext causes decryption to fail.

## Phase 3 Acknowledgements

`DELIVERY_ACK` (`0x06`) is created by the recipient Go client after it decrypts
and stores a DATA message. Its HPKE plaintext is 26 bytes: inner version (1),
content type (1), delivery timestamp in Unix milliseconds (8), and the original
message ID (16). The ACK reuses that message ID and reverses the DATA packet's
node IDs and user hashes. The sender client accepts final delivery only after
HPKE authentication, envelope validation, and matching the message to its local
outgoing history.

## Nearby Pairing Packets

These packets are implemented in firmware for an optional node-assisted
pairing variant; the current GUI Nearby button instead uses Wi-Fi mDNS/TCP
between the laptops and does not transmit them. When used, `CONTACT_ANNOUNCE`
(`0x09`) and `CONTACT_ACCEPT` (`0x0a`) exchange the same public contact card
that a QR code carries, over LoRa, while both users have explicitly enabled a
short pairing window on their local nodes. They are
ephemeral: nodes hold them only in RAM, never in the durable LittleFS queues,
and they use TTL 1 with no relaying. Announce packets use the broadcast node
ID `0xffff` for destination and next hop and a zero recipient hash; accept
packets are unicast from the accepting user's node to the announcer's node.

The payload is a compact binary card (not QR JSON):

| Size | Field |
|---:|---|
| 1 byte | Payload version (`0x01`) |
| 1 byte | Label length (0–16) |
| Variable | Printable-ASCII display label (an unverified hint) |
| 32 bytes | X25519 public key |
| 8 bytes | User hash: `SHA256(public_key)[:8]` |
| 16 bytes | Pairing-session nonce |

The user hash must match the public key and the header sender hash. There is
no HPKE protection: the public key is public, the recipient key is not yet
known, and authenticity is established by both users comparing a 6-digit code
derived from both public keys and both session nonces before either client
saves the contact. A node repeats an announce at most three times and an
accept at most twice, only inside the pairing window, after CAD/backoff, and
only when no durable DATA packet is due for transmission.

`CUSTODY_ACK` (`0x08`) is a header-only node transport packet with no payload.
It reverses the stored DATA or DELIVERY_ACK endpoints and repeats the message
ID. It tells the source node to stop retrying a packet that the destination
stored durably. It is not end-user delivery evidence and cannot set the GUI to
`delivered`. A duplicate durable packet causes custody to be sent again; ACK
packets do not recursively generate delivery ACKs.
