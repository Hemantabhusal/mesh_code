# Secure Offline-First LoRa Mesh Communication System

This repository contains the native Go client and Heltec WiFi LoRa 32 V3 firmware for a bounded four-node offline messaging system.

## Repository Layout

```text
client/      Go client, security, packet handling, and TUI
firmware/    PlatformIO Arduino firmware for Heltec WiFi LoRa 32 V3
protocol/    Language-independent packet specification
```

## Implemented Foundation

- A versioned 36-byte outer packet header with a practical 200-byte packet limit.
- Matching Go and C++ packet codecs using network byte order.
- Persistent X25519 client identity stored with restricted file permissions.
- HKDF-SHA-256 key derivation and AES-256-GCM authenticated encryption.
- Client-owned message states and local pending queue behavior.
- A native Go TUI for recipient entry, short-message composition, and queue display.
- A PlatformIO firmware target that compiles for the Heltec WiFi LoRa 32 V3.

LoRa transmission, the local HTTP API, relay forwarding, mailbox delivery, and route repair require validation on the Heltec hardware and are not implemented in this foundation.

## Requirements

- Go 1.26 or later
- PlatformIO Core 6.1 or later
- A C++17 host compiler for the portable firmware protocol test

## Commands

Run the Go client:

```bash
make client
```

Run all Go tests:

```bash
make test
```

Build the Heltec firmware:

```bash
make firmware
```

Run the full available verification suite:

```bash
make verify
```
