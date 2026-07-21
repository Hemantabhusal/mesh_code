# Actual Development Progress

> **Last updated:** 2026-07-21  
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
| 1. Wi-Fi AP and local API | Not started | No firmware HTTP API or client-to-node connection exists. |
| 2. Identity, E2EE and direct messaging | Software foundation | Client identity, contact exchange, HPKE and packet codecs pass host tests. |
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

This software is a tested foundation, not an end-to-end implementation. The local node API, persistent node queue, mailbox delivery, relay forwarding and route repair still require hardware integration.

## Next Milestone

Phase 1 will add the smallest useful client-to-node boundary:

1. Define the local HTTP API contract.
2. Start a node-specific Wi-Fi access point.
3. Implement status, send and pull endpoints.
4. Verify that the Go client can exchange opaque packet blobs with a node.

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
