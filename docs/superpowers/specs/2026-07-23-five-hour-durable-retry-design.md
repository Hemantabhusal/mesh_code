# Five-Hour Durable Retry Design

## Decision

Replace the eight-attempt terminal retry policy with a five-hour cumulative
powered-time window. A queued ciphertext survives node restarts in LittleFS;
time while the node is completely powered off does not reduce its remaining
retry lifetime.

The rejected alternatives are continuing to use a fixed attempt count, which
expires too quickly during normal outages, and using an absolute wall-clock
deadline, which the ESP32 cannot reliably enforce after power loss without an
RTC or external time source.

## Retry Policy

- Preserve the existing fast exponential retries for the first eight attempts.
- After the fast attempts, retry every five minutes with jitter.
- Accumulate powered retry time between attempts and expire once it reaches
  five hours. Expiry may occur up to one slow interval after the exact boundary.
- Persist accumulated powered time with the packet. On restart, retry promptly
  and continue from the persisted accumulated time.
- Saturate the fast-attempt counter at eight; elapsed powered time, not attempt
  count, controls expiry.
- Apply the five-hour expiry only to DATA that has not transferred custody.
- Keep a transport-only DELIVERY_ACK on slow retry until its custody
  acknowledgement arrives; it is the sender's only final delivery proof.

## Custody And Deletion

The five-hour timer covers failure to transfer custody to the destination node.
Once a DATA packet receives a valid custody acknowledgement, radio retries stop
and the existing `waiting_ack` flow continues. The destination inbox continues
to retain the ciphertext until its intended client pulls and acknowledges it.

If custody is not transferred within five powered hours, DATA enters `expired`.
The node retains that terminal record until the authenticated sender client has
persisted the state and acknowledges cleanup; it is never silently discarded.
A transport-only DELIVERY_ACK is not automatically expired. It remains durable
and retries slowly until the sender node returns its custody acknowledgement,
which safely removes the acknowledgement from the outbound queue.

## Persistence Compatibility

Bump the LittleFS snapshot format and add accumulated powered milliseconds to
each outbound record. Continue decoding version-1 snapshots by assigning their
existing packets zero accumulated time, so reflashing does not discard queued
ciphertexts.

## Verification

Host tests will cover the fast-to-slow transition, no early expiry, expiry at
five powered hours, restart continuation, version-1 snapshot migration, DATA
cleanup semantics, and DELIVERY_ACK retention. Existing protocol, API, client,
and firmware build checks must continue to pass. A later physical smoke test
only needs to confirm retries continue beyond the old eight-attempt boundary;
waiting five real hours is unnecessary because the host state tests exercise
the full duration deterministically.
