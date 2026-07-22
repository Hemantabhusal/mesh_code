# Phase 3 Durable Delivery Design

## Objective

Make the direct Phase 2 path restart-safe and usable when either desktop client
is disconnected. The Heltec nodes persist opaque packets, retry autonomously,
and retain destination mailboxes. The sender displays `delivered` only after its
Go client verifies an HPKE-authenticated `DELIVERY_ACK` from the recipient.

## Scope

Phase 3 remains a direct Node A-to-Node Z implementation with one active user
identity per node during physical testing. It does not add relays, route
discovery, multiple simultaneous users, background desktop polling, or a
session ratchet.

## Durable Node State

Firmware keeps fixed-capacity outbound and inbox records in RAM and serializes
them into one versioned, checksummed LittleFS snapshot. Each mutation is written
to a temporary file, flushed, and renamed before the API reports success. At
boot, the snapshot is validated and used to rebuild the indexes; a corrupt
snapshot fails closed instead of being silently replaced.

An outbound record contains the complete packet, retry count, and transport
state. An inbox record contains the complete packet and derives its recipient
from the authenticated outer header. Queue sizes, retries, and pull batches stay
bounded. Retry deadlines use `millis()` only within the current boot; after a
restart, pending records become immediately eligible while their persisted
attempt counts remain intact. A record expires after the configured maximum
attempt count, avoiding a false wall-clock assumption on an offline ESP32.

## Radio Acknowledgements

After durably storing a DATA or DELIVERY_ACK packet, the destination node sends
a `CUSTODY_ACK` carrying the same message ID and reversed endpoint metadata.
The source node stops retrying DATA after matching custody and retains it in
`waiting_ack`. A DELIVERY_ACK record is removed after custody because ACKs do
not trigger further delivery acknowledgements. Duplicate received packets are
not stored twice, but do cause custody to be sent again.

Custody ACK is node transport evidence, not end-user delivery evidence. It is
not presented as `delivered` and does not replace endpoint authentication.

## Client Delivery Acknowledgement

Pull becomes non-destructive. After decrypting a DATA packet, the recipient
client creates a compact acknowledgement envelope containing the original
message ID and timestamp, protects it with the existing authenticated HPKE
mode, and submits it as `DELIVERY_ACK`. Only after the local node durably accepts
that ACK does the client acknowledge removal of the DATA mailbox entry.

The sender client decrypts and validates the DELIVERY_ACK, updates the matching
outgoing history row to `delivered`, confirms cleanup of the original node
outbox record, and acknowledges removal of the ACK mailbox entry. Invalid ACKs
are rejected and cannot change history. ACK packets never generate ACK packets.

## Local API And Visible State

The API reports durable acceptance, persistent queue depths, authenticated
outbox status, non-destructive mailbox pulls, mailbox acknowledgement, and
verified-delivery confirmation. The client synchronizes node transport state
when **Check messages** is pressed. Visible outgoing states are submitting,
queued on node, transmitting/retrying, waiting for delivery acknowledgement,
delivered, failed, and expired.

## Failure Rules

- A LittleFS write failure rejects the mutation and never reports acceptance.
- Full queues return `queue_full`; records are never silently evicted.
- Radio failure schedules bounded retry with exponential delay capped at a
  small maximum.
- Corrupt, forged, wrongly addressed, or undecryptable ACKs never mark a
  message delivered.
- Inbox records remain until the authenticated local client acknowledges them.
- Nodes log packet identifiers and transport metadata only, never plaintext.

## Verification Boundary

Portable tests cover snapshot corruption/recovery, write-before-accept,
restart restoration, queue limits, recipient separation, retry/expiry,
duplicate custody behavior, non-destructive pull, and acknowledgement cleanup.
Go tests cover ACK encoding, HPKE verification, forged ACK rejection, history
transitions, and API contracts. Physical acceptance requires sender and
destination restart recovery, client-offline delivery, automatic retry,
queue-full behavior, and verified final delivery on Nodes A and Z.
