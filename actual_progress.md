# Actual Development Progress

> **Last updated:** 2026-07-21  
> **Purpose:** Record work that has been implemented or physically verified.  
> **Roadmap:** `../phase_flow.md` describes the intended development order and may change as hardware evidence is collected.

## Recording Rules

- Record a feature as complete only after its relevant test or hardware check passes.
- Keep planned work separate from verified work.
- Record the command, measurement, or observation used as evidence.
- Do not present host-side tests as proof of LoRa communication.
- Update the proposal and final report from this file only after the recorded result is repeatable.

## Current Phase Status

| Phase | Status | Verified boundary |
|---:|---|---|
| 0. Hardware and raw LoRa | Complete | All four boards passed radio tests; C and Z achieved 100% PDR in both 100-packet directions, and controlled contention verified CAD/backoff. |
| 1. Wi-Fi AP and local API | Not started | No firmware HTTP API or client-to-node connection exists. |
| 2. Identity, E2EE and direct messaging | Software foundation only | Identity, contact exchange, message protection and packet code pass host tests; no hardware delivery yet. |
| 3. Mailbox, ACK and offline queue | Partially designed | Client history states exist; node-side LittleFS queue, mailbox and ACK flow are not implemented. |
| 4. Multiple users per node | Not started | Multi-client node behavior is not implemented. |
| 5. One-hop relay | Algorithm foundation only | ETX route selection passes host tests; real relay forwarding is not implemented. |
| 6. Route repair | Algorithm foundation only | Candidate selection logic exists; failure detection and hardware route repair are not integrated. |
| 7. Evaluation and demo hardening | Not started | Initial Phase 0 radio diagnostics exist, but formal scenario measurements have not started. |

## Progress Log

### 2026-07-21 - Hardware Arrival and Basic Bring-Up

**Work performed**

- Powered all four Heltec WiFi LoRa 32 V3 boards through USB-C.
- Connected each board to the Arch Linux development laptop.
- Observed the factory firmware and OLED output on every board.
- Opened the serial monitor on `/dev/ttyUSB0` at 115200 baud.

**Evidence**

```text
USB VID:PID: 10C4:EA60
Interface: CP2102 USB to UART Bridge Controller
OLED: LORA MODE 0
Serial output: into deep sleep
```

**Result**

All four boards passed the basic power, USB-UART, ESP32 boot and OLED checks. This does not yet verify the SX1262 radio, antenna performance or LoRa packet delivery.

### 2026-07-21 - Existing Software Baseline Audit

**Work verified**

- Go/Fyne desktop client with QR contact import and local contact names.
- Persistent X25519 client identity and authenticated HPKE message protection.
- SQLite conversation history and truthful `waiting_for_node` state.
- Go packet codec and C++ firmware packet codec.
- Host-tested ETX selection for direct and one-relay candidates.
- PlatformIO firmware target for Heltec WiFi LoRa 32 V3.

**Verification**

```bash
make verify
```

The Go tests, Go vet, C++ protocol test, C++ routing test and PlatformIO firmware build completed successfully. The firmware build used 5.6% of available RAM and 7.9% of the configured application flash region.

**Current limitation**

At the time of this baseline audit, the firmware entry point printed configuration values only. It did not initialize the SX1262, transmit LoRa packets, expose the local HTTP API or manage persistent queues. The existing software was a useful tested foundation, but not an end-to-end messaging implementation.

### 2026-07-21 - Phase 0 Radio Diagnostic Implementation

**Work implemented**

- Added a reusable RadioLib transport for the Heltec V3 SX1262 pin mapping.
- Added node-specific PlatformIO environments for Nodes A, B, C and Z.
- Added serial commands so any node can initiate a directional packet test.
- Reused the real protocol header for numbered probe and hop-acknowledgement packets.
- Added channel activity detection with bounded random backoff before transmission.
- Added serial measurements for RSSI, SNR, acknowledgement timeout, PDR and round-trip time.
- Added host tests for diagnostic packet construction, command validation and metric calculations.

**Verification**

```bash
make verify
pio run --project-dir firmware -e node_a -e node_b -e node_c -e node_z
```

All client tests, static checks, portable C++ tests and the default firmware build passed. All four node environments compiled successfully. The Phase 0 firmware uses 6.1% of available RAM and 10.1% of the configured application flash region.

### 2026-07-21 - Two-Node LoRa Verification and Receive Fix

**Work performed**

- Flashed Node A as node ID 1 and Node B as node ID 2.
- Confirmed SX1262 initialization and bidirectional over-air probe delivery at 866 MHz.
- Identified unreliable delivery caused by short repeated receive windows.
- Replaced idle blocking receive windows with continuous interrupt-driven reception.
- Repeated short bidirectional tests and a longer 50-packet A-to-B test.

**Measured result**

```text
A -> B: 10/10 acknowledged, PDR 100%, no timeouts
B -> A: 10/10 acknowledged, PDR 100%, no timeouts
A -> B: 50/50 acknowledged, PDR 100%, no timeouts
50-packet RTT: average 260.84 ms, minimum 240 ms, maximum 277 ms
Observed link: RSSI approximately -16 to -17 dBm, SNR approximately 12 to 13.8 dB
```

**Known boundary**

These measurements verify direct communication between Nodes A and B at short indoor range. They do not yet verify Nodes C and Z, longer-distance behavior, relay forwarding or route repair.

### 2026-07-21 - Nodes C and Z Radio Verification

**Work performed**

- Flashed Node C as node ID 3 and Node Z as node ID 4.
- Confirmed the expected 866 MHz radio profile on both boards.
- Ran ten acknowledged probes in each direction.

**Measured result**

```text
C -> Z: 10/10 acknowledged, PDR 100%, no timeouts
Z -> C: 10/10 acknowledged, PDR 100%, no timeouts
C -> Z RTT: average 264.10 ms, minimum 250 ms, maximum 279 ms
Z -> C RTT: average 256.40 ms, minimum 243 ms, maximum 279 ms
Observed link: RSSI approximately -17 to -18 dBm, SNR approximately 12 to 13.5 dB
```

**Known boundary**

All four physical boards have now transmitted and received LoRa packets successfully.

### 2026-07-21 - Phase 0 Acceptance Tests

**Tests performed**

- Ran 100 acknowledged probes from Node C to Node Z.
- Ran 100 acknowledged probes from Node Z to Node C.
- Started one probe from each node approximately 40 ms apart to force channel contention.

**Measured result**

```text
C -> Z: 100/100 acknowledged, PDR 100%, average RTT 262.36 ms
C -> Z RTT range: 241-389 ms
Z -> C: 100/100 acknowledged, PDR 100%, average RTT 259.55 ms
Z -> C RTT range: 241-281 ms
Controlled contention: CAD busy detected, randomized backoff 59 ms
```

The PDR exceeded the Phase 0 minimum threshold of 90%. During controlled contention, both half-duplex nodes were intentionally acting as senders, so delivery was not expected; the test verified that the second node detected channel activity and delayed its transmission.

## Immediate Next Milestone

Begin Phase 1 using the verified radio transport:

1. Define the minimal client-to-node HTTP API contract.
2. Start a node-specific Wi-Fi access point.
3. Implement status, send and pull endpoints without adding routing or mailbox behavior prematurely.
4. Verify the Go client can reach the node and exchange packet blobs locally.

Phase 0 is complete. Longer-range measurements remain useful evaluation work, but they do not block Phase 1 development.

## Entry Template

Use this structure for later work:

```text
Date and phase:
Objective:
Implementation or test performed:
Evidence or command:
Measured result:
Known limitation:
Next action:
```
