#pragma once

#include <cstdint>

#ifndef MESH_NODE_ID
#define MESH_NODE_ID 1
#endif

namespace mesh::config {

inline constexpr char kFirmwareVersion[] = "0.2.0-phase0";
inline constexpr std::uint16_t kNodeId = MESH_NODE_ID;
inline constexpr float kRadioFrequencyMHz = 866.0F;
inline constexpr float kRadioBandwidthKHz = 125.0F;
inline constexpr std::uint8_t kRadioSpreadingFactor = 7;
inline constexpr std::uint8_t kRadioCodingRate = 5;
inline constexpr std::int8_t kRadioTransmitPowerDbm = 10;
inline constexpr std::uint16_t kRadioPreambleSymbols = 8;
inline constexpr float kRadioTcxoVoltage = 1.6F;

inline constexpr std::uint32_t kIdleReceiveTimeoutMs = 100;
inline constexpr std::uint32_t kAcknowledgementTimeoutMs = 1200;
inline constexpr std::uint32_t kProbeIntervalMs = 500;
inline constexpr std::uint8_t kCadAttempts = 3;
inline constexpr std::uint32_t kCadBackoffMinimumMs = 30;
inline constexpr std::uint32_t kCadBackoffMaximumMs = 120;

static_assert(kNodeId > 0 && kNodeId < UINT16_MAX, "MESH_NODE_ID must be 1..65534");

}  // namespace mesh::config
