#pragma once

#include <cstdint>

#include "mesh/protocol.hpp"

namespace mesh::phase0 {

inline constexpr std::uint16_t kMaximumProbeCount = 1000;

enum class CommandKind : std::uint8_t {
    Invalid,
    Probe,
    Status,
    Help,
};

struct Command {
    CommandKind kind{CommandKind::Invalid};
    std::uint16_t destination_node{};
    std::uint16_t packet_count{};
};

struct ProbeStats {
    std::uint32_t requested{};
    std::uint32_t transmitted{};
    std::uint32_t acknowledged{};
    std::uint32_t timeouts{};
    std::uint32_t cad_busy{};
    std::uint64_t ack_rtt_total_ms{};
    std::uint32_t ack_rtt_min_ms{};
    std::uint32_t ack_rtt_max_ms{};

    float pdr_percent() const;
    float average_rtt_ms() const;
};

protocol::Header make_probe(
    std::uint16_t source_node,
    std::uint16_t destination_node,
    std::uint32_t sequence);

protocol::Header make_acknowledgement(
    const protocol::Header& probe,
    std::uint16_t local_node);

bool is_probe_for(const protocol::Header& header, std::uint16_t local_node);

bool is_acknowledgement_for(
    const protocol::Header& header,
    std::uint16_t local_node,
    std::uint16_t expected_source,
    std::uint32_t expected_sequence);

std::uint32_t sequence_from(const protocol::Header& header);

Command parse_command(const char* input, std::uint16_t local_node);

}  // namespace mesh::phase0
