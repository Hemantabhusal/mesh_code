# Packet Format Version 1

The protocol uses network byte order for multi-byte integers. A packet is limited to 200 bytes: a fixed 36-byte outer header followed by at most 164 bytes of payload.

| Offset | Size | Field |
|---:|---:|---|
| 0 | 1 | Protocol version |
| 1 | 1 | Packet type |
| 2 | 1 | Flags |
| 3 | 1 | Time to live |
| 4 | 2 | Source node ID |
| 6 | 2 | Destination node ID |
| 8 | 2 | Next-hop node ID |
| 10 | 16 | Message ID |
| 26 | 8 | Recipient user hash |
| 34 | 2 | Payload length |
| 36 | 0-164 | Payload |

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

Client encryption currently uses static X25519 identities, HKDF-SHA-256 key derivation, and AES-256-GCM. The 12-byte nonce is prepended to the ciphertext, and the 16-byte GCM tag is appended by the cipher. The complete outer header is supplied as authenticated associated data.
