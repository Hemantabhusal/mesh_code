#pragma once

#include <array>
#include <cstddef>
#include <cstdint>

namespace mesh::protocol {

inline constexpr std::uint8_t kVersion2 = 2;
inline constexpr std::size_t kHeaderSize = 44;
inline constexpr std::size_t kMaxPacketSize = 220;
inline constexpr std::uint16_t kMaxPayloadSize = kMaxPacketSize - kHeaderSize;

enum class PacketType : std::uint8_t {
    Data = 0x01,
    Hello = 0x02,
    RouteRequest = 0x03,
    RouteReply = 0x04,
    HopAcknowledgement = 0x05,
    DeliveryAcknowledgement = 0x06,
    NegativeAcknowledgement = 0x07,
    CustodyAcknowledgement = 0x08,
    ContactAnnounce = 0x09,
    ContactAccept = 0x0a,
};

inline constexpr std::uint16_t kBroadcastNodeId = 0xffffU;

inline constexpr std::uint8_t kFlagAckRequested = 1U << 0U;
inline constexpr std::uint8_t kFlagRelayed = 1U << 1U;
inline constexpr std::uint8_t kFlagRouteRepair = 1U << 2U;

struct Header {
    std::uint8_t version{};
    PacketType type{};
    std::uint8_t flags{};
    std::uint8_t ttl{};
    std::uint16_t source_node{};
    std::uint16_t destination_node{};
    std::uint16_t next_hop_node{};
    std::array<std::uint8_t, 16> message_id{};
    std::array<std::uint8_t, 8> sender_hash{};
    std::array<std::uint8_t, 8> recipient_hash{};
};

bool operator==(const Header& lhs, const Header& rhs);

bool encode_header(
    const Header& header,
    std::uint16_t payload_length,
    std::uint8_t* output,
    std::size_t output_size);

bool decode_header(
    const std::uint8_t* encoded,
    std::size_t encoded_size,
    Header& header,
    std::uint16_t& payload_length);

bool make_custody_ack(
    const Header& received,
    std::uint16_t local_node_id,
    Header& acknowledgement);

}  // namespace mesh::protocol
