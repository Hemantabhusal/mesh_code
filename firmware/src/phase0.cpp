#include "mesh/phase0.hpp"

#include <cstdio>
#include <cstring>

namespace mesh::phase0 {
namespace {

constexpr std::uint8_t kMarkerFirst = 0x50;
constexpr std::uint8_t kMarkerSecond = 0x30;

bool valid_node(std::uint32_t node) {
    return node > 0 && node < UINT16_MAX;
}

bool has_marker(const protocol::Header& header) {
    return header.message_id[4] == kMarkerFirst &&
           header.message_id[5] == kMarkerSecond;
}

void store_sequence(protocol::Header& header, std::uint32_t sequence) {
    header.message_id[0] = static_cast<std::uint8_t>(sequence >> 24U);
    header.message_id[1] = static_cast<std::uint8_t>(sequence >> 16U);
    header.message_id[2] = static_cast<std::uint8_t>(sequence >> 8U);
    header.message_id[3] = static_cast<std::uint8_t>(sequence);
    header.message_id[4] = kMarkerFirst;
    header.message_id[5] = kMarkerSecond;
}

}  // namespace

float ProbeStats::pdr_percent() const {
    if (transmitted == 0) {
        return 0.0F;
    }
    return 100.0F * static_cast<float>(acknowledged) /
           static_cast<float>(transmitted);
}

float ProbeStats::average_rtt_ms() const {
    if (acknowledged == 0) {
        return 0.0F;
    }
    return static_cast<float>(ack_rtt_total_ms) /
           static_cast<float>(acknowledged);
}

protocol::Header make_probe(
    std::uint16_t source_node,
    std::uint16_t destination_node,
    std::uint32_t sequence) {
    protocol::Header header{};
    header.version = protocol::kVersion2;
    header.type = protocol::PacketType::Hello;
    header.flags = protocol::kFlagAckRequested;
    header.ttl = 1;
    header.source_node = source_node;
    header.destination_node = destination_node;
    header.next_hop_node = destination_node;
    store_sequence(header, sequence);
    return header;
}

protocol::Header make_acknowledgement(
    const protocol::Header& probe,
    std::uint16_t local_node) {
    protocol::Header header{};
    header.version = protocol::kVersion2;
    header.type = protocol::PacketType::HopAcknowledgement;
    header.ttl = 1;
    header.source_node = local_node;
    header.destination_node = probe.source_node;
    header.next_hop_node = probe.source_node;
    header.message_id = probe.message_id;
    return header;
}

bool is_probe_for(const protocol::Header& header, std::uint16_t local_node) {
    return local_node != 0 &&
           header.version == protocol::kVersion2 &&
           header.type == protocol::PacketType::Hello &&
           header.source_node != 0 &&
           header.source_node != local_node &&
           header.destination_node == local_node &&
           header.next_hop_node == local_node &&
           (header.flags & protocol::kFlagAckRequested) != 0 &&
           has_marker(header);
}

bool is_acknowledgement_for(
    const protocol::Header& header,
    std::uint16_t local_node,
    std::uint16_t expected_source,
    std::uint32_t expected_sequence) {
    return local_node != 0 && expected_source != 0 &&
           header.version == protocol::kVersion2 &&
           header.type == protocol::PacketType::HopAcknowledgement &&
           header.source_node == expected_source &&
           header.destination_node == local_node &&
           header.next_hop_node == local_node &&
           has_marker(header) &&
           sequence_from(header) == expected_sequence;
}

std::uint32_t sequence_from(const protocol::Header& header) {
    return (static_cast<std::uint32_t>(header.message_id[0]) << 24U) |
           (static_cast<std::uint32_t>(header.message_id[1]) << 16U) |
           (static_cast<std::uint32_t>(header.message_id[2]) << 8U) |
           static_cast<std::uint32_t>(header.message_id[3]);
}

Command parse_command(const char* input, std::uint16_t local_node) {
    if (input == nullptr) {
        return {};
    }
    if (std::strcmp(input, "status") == 0) {
        return {CommandKind::Status, 0, 0};
    }
    if (std::strcmp(input, "help") == 0) {
        return {CommandKind::Help, 0, 0};
    }

    unsigned int destination = 0;
    unsigned int packet_count = 0;
    char trailing = '\0';
    const int matched = std::sscanf(
        input, "probe %u %u %c", &destination, &packet_count, &trailing);
    if (matched != 2 || !valid_node(destination) || destination == local_node ||
        packet_count == 0 || packet_count > kMaximumProbeCount) {
        return {};
    }
    return {
        CommandKind::Probe,
        static_cast<std::uint16_t>(destination),
        static_cast<std::uint16_t>(packet_count),
    };
}

}  // namespace mesh::phase0
