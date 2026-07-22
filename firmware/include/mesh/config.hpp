#pragma once

#include <cstddef>
#include <cstdint>

#ifndef MESH_AP_PASSWORD
#define MESH_AP_PASSWORD "mesh-phase1"
#endif

#ifndef MESH_NODE_ID
#define MESH_NODE_ID 1
#endif

namespace mesh::config {

inline constexpr char kFirmwareVersion[] = "0.5.0-dev";
inline constexpr std::uint8_t kLocalApiVersion = 2;
inline constexpr std::uint16_t kNodeId = MESH_NODE_ID;
inline constexpr float kRadioFrequencyMHz = 866.0F;
inline constexpr float kRadioBandwidthKHz = 125.0F;
inline constexpr std::uint8_t kRadioSpreadingFactor = 7;
inline constexpr std::uint8_t kRadioCodingRate = 5;
inline constexpr std::int8_t kRadioTransmitPowerDbm = 10;
inline constexpr std::uint16_t kRadioPreambleSymbols = 8;
inline constexpr float kRadioTcxoVoltage = 1.6F;

inline constexpr char kAccessPointPassword[] = MESH_AP_PASSWORD;
inline constexpr std::uint16_t kLocalApiPort = 80;
inline constexpr std::size_t kMaximumClientSessionIdLength = 64;
inline constexpr std::size_t kMaximumPullBatch = 4;

inline constexpr std::uint32_t kAcknowledgementTimeoutMs = 1200;
inline constexpr std::uint8_t kCadAttempts = 3;
inline constexpr std::uint32_t kCadBackoffMinimumMs = 30;
inline constexpr std::uint32_t kCadBackoffMaximumMs = 120;
inline constexpr std::uint32_t kRetryJitterMaximumMs = 250;

static_assert(kNodeId > 0 && kNodeId < UINT16_MAX, "MESH_NODE_ID must be 1..65534");
static_assert(
    sizeof(kAccessPointPassword) - 1 >= 8,
    "MESH_AP_PASSWORD must contain at least 8 characters");

}  // namespace mesh::config
