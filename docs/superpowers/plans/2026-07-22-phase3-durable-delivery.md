# Phase 3 Durable Delivery Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Persist and retry direct encrypted packets across node/client disconnection and accept final delivery only after an authenticated recipient acknowledgement.

**Architecture:** `LocalApiState` remains the portable bounded state machine, backed by a small byte-storage interface and an atomic LittleFS implementation on ESP32. DATA and DELIVERY_ACK share the durable direct transport; CUSTODY_ACK stops node retries, while only client-verified HPKE DELIVERY_ACK changes chat history to delivered.

**Tech Stack:** Go 1.26, SQLite, CIRCL HPKE, Fyne, C++17, Arduino ESP32 LittleFS/WebServer, RadioLib, PlatformIO.

---

## File Structure

- Create `client/internal/message/delivery_ack.go` and test: protected ACK envelope codec.
- Modify `client/internal/history/store.go` and test: Phase 3 state transitions.
- Modify `client/internal/nodeapi/client.go` and test: durable send, status, pull acknowledgement, outbox status, delivery confirmation.
- Modify `client/internal/chat/direct.go` and test: DATA/ACK synchronization and verification.
- Modify `client/internal/gui/window.go` and test: display/synchronize Phase 3 states.
- Create `firmware/include/mesh/state_persistence.hpp`: storage byte interface.
- Create `firmware/include/mesh/littlefs_state_persistence.hpp` and `firmware/src/littlefs_state_persistence.cpp`: atomic ESP32 storage adapter.
- Modify `firmware/include/mesh/local_api_state.hpp`, `firmware/src/local_api_state.cpp`, and test: persistent queue/mailbox state machine.
- Modify `firmware/include/mesh/local_api.hpp` and `firmware/src/local_api.cpp`: Phase 3 HTTP contract.
- Modify `firmware/src/main.cpp`: due retry processing and custody ACK handling.
- Modify `firmware/include/mesh/config.hpp`: bounded capacities and retry constants.
- Modify `Makefile`, `protocol/packet-v2.md`, `README.md`, `actual_progress.md`, and `phase_flow.md`: verification and truthful status.

### Task 1: ACK Envelope And History States

- [ ] Add failing Go tests requiring a 26-byte delivery-ACK plaintext containing version, content type, timestamp, and original 16-byte message ID; reject malformed versions, lengths, timestamps, and IDs.
- [ ] Run `go test -count=1 ./internal/message`; expect failure because `EncodeDeliveryAck` and `DecodeDeliveryAck` do not exist.
- [ ] Implement the compact ACK codec without changing the 100-byte DATA envelope.
- [ ] Add failing history tests for `submitting -> queued_on_node -> transmitting -> waiting_ack -> delivered`, plus expired and invalid transition rejection.
- [ ] Implement one explicit outgoing transition method and run `go test -count=1 ./internal/message ./internal/history` to GREEN.
- [ ] Commit the focused client model change.

### Task 2: Phase 3 Node API Client

- [ ] Add failing `httptest` contracts requiring `accepted_durable`, persistent queue depth fields, authenticated outbox status retrieval, non-destructive pull acknowledgement, and delivery confirmation.
- [ ] Run `go test -count=1 ./internal/nodeapi`; expect failures from missing methods/fields and the old acceptance status.
- [ ] Implement typed `OutboxStatus`, `AcknowledgePulled`, `ConfirmDelivery`, and `Outbox` methods with the existing bounded response reader and authorization token.
- [ ] Run the focused node API tests to GREEN and commit.

### Task 3: Portable Durable Firmware State

- [ ] Extend `local_api_state_test.cpp` with a memory persistence fake and failing checks for write-before-accept, save failure rollback, reboot reload, non-destructive pull, authenticated removal, duplicate detection, custody matching, retry deadlines, expiry, queue full, and recipient isolation.
- [ ] Run `make firmware-local-api`; expect compile failures for the new persistence/state API.
- [ ] Add the byte persistence interface and implement a versioned snapshot with explicit lengths and CRC32; never serialize raw padded structs.
- [ ] Refactor `LocalApiState` to persist every accepted mutation, expose due outbound records, process custody ACKs, and retain DATA in `waiting_ack` while removing a custody-confirmed DELIVERY_ACK.
- [ ] Run `make firmware-local-api` to GREEN and commit.

### Task 4: LittleFS And Radio Retry Integration

- [ ] Add portable protocol tests for custody ACK construction and strict reversed endpoint matching; verify RED with `make firmware-protocol`.
- [ ] Implement custody ACK construction and matching without payload or ACK-of-ACK behavior.
- [ ] Implement the LittleFS adapter using `/mesh-state.tmp` then rename to `/mesh-state.bin`; load missing state as empty and reject corrupt existing state.
- [ ] Change the main loop to transmit only due records, persist retry outcomes, send custody after durable receive, and continue retrying without a connected client.
- [ ] Add metadata-only logs for durable acceptance, retry, custody, expiry, and persistence errors.
- [ ] Run `make firmware-protocol firmware-local-api` and `pio run -e node_a -e node_z`; commit when GREEN.

### Task 5: Firmware HTTP Contract

- [ ] Update the portable/API-facing state tests first for durable send response semantics, non-destructive pull, pull acknowledgement, per-user outbox statuses, and verified-delivery cleanup.
- [ ] Add `/v1/outbox`, `/v1/pull/ack`, and `/v1/delivery/confirm`; change status depths to persistent fields and send success to `accepted_durable`.
- [ ] Ensure every handler remains bounded and returns `queue_full`, `storage_error`, `invalid_packet`, or `unauthorized` explicitly.
- [ ] Re-run portable tests and both firmware builds; commit.

### Task 6: Client ACK Orchestration And GUI State

- [ ] Extend the fake packet node and add failing direct-service tests proving: DATA produces one authenticated DELIVERY_ACK, ACK submission precedes mailbox removal, duplicate DATA resends ACK, valid ACK marks the original outgoing message delivered, forged ACK does not, and ACK never produces ACK.
- [ ] Implement DATA/DELIVERY_ACK branching with the existing HPKE context and associated data. Synchronize outbox transport states before mailbox processing.
- [ ] Add focused GUI tests for the new state labels and sync results, then implement the minimal display changes.
- [ ] Run `go test -count=1 ./...` and `go vet ./...`; commit.

### Task 7: Software Verification And Handoff

- [ ] Run `gofmt` on all modified Go files and compile all four firmware profiles.
- [ ] Run `make verify`; require zero test, vet, portable C++, or PlatformIO failures.
- [ ] Run `git diff --check`, inspect the full diff, and update protocol/README/progress documents with software-complete but physical-pending status.
- [ ] Commit the Phase 3 software implementation.
- [ ] Flash physical Nodes A and Z only after the user reviews the software and confirms the corrected port mapping.
