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
