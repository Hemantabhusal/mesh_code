#include "mesh/protocol.hpp"

#include <algorithm>

namespace mesh::protocol {
namespace {

bool valid_type(PacketType type) {
    const auto value = static_cast<std::uint8_t>(type);
    return value >= static_cast<std::uint8_t>(PacketType::Data) &&
           value <= static_cast<std::uint8_t>(PacketType::CustodyAcknowledgement);
}

void put_u16(std::uint8_t* output, std::uint16_t value) {
    output[0] = static_cast<std::uint8_t>(value >> 8U);
    output[1] = static_cast<std::uint8_t>(value & 0xffU);
}

std::uint16_t read_u16(const std::uint8_t* input) {
    return static_cast<std::uint16_t>(
        (static_cast<std::uint16_t>(input[0]) << 8U) |
        static_cast<std::uint16_t>(input[1]));
}

bool valid_header(const Header& header) {
    return header.version == kVersion2 && valid_type(header.type) && header.ttl > 0;
}

}  // namespace

bool operator==(const Header& lhs, const Header& rhs) {
    return lhs.version == rhs.version &&
           lhs.type == rhs.type &&
           lhs.flags == rhs.flags &&
           lhs.ttl == rhs.ttl &&
           lhs.source_node == rhs.source_node &&
           lhs.destination_node == rhs.destination_node &&
           lhs.next_hop_node == rhs.next_hop_node &&
           lhs.message_id == rhs.message_id &&
           lhs.sender_hash == rhs.sender_hash &&
           lhs.recipient_hash == rhs.recipient_hash;
}

bool encode_header(
    const Header& header,
    std::uint16_t payload_length,
    std::uint8_t* output,
    std::size_t output_size) {
    if (output == nullptr || output_size < kHeaderSize ||
        payload_length > kMaxPayloadSize || !valid_header(header)) {
        return false;
    }

    output[0] = header.version;
    output[1] = static_cast<std::uint8_t>(header.type);
    output[2] = header.flags;
    output[3] = header.ttl;
    put_u16(output + 4, header.source_node);
    put_u16(output + 6, header.destination_node);
    put_u16(output + 8, header.next_hop_node);
    std::copy(header.message_id.begin(), header.message_id.end(), output + 10);
    std::copy(header.sender_hash.begin(), header.sender_hash.end(), output + 26);
    std::copy(header.recipient_hash.begin(), header.recipient_hash.end(), output + 34);
    put_u16(output + 42, payload_length);
    return true;
}

bool decode_header(
    const std::uint8_t* encoded,
    std::size_t encoded_size,
    Header& header,
    std::uint16_t& payload_length) {
    if (encoded == nullptr || encoded_size < kHeaderSize) {
        return false;
    }

    Header decoded{};
    decoded.version = encoded[0];
    decoded.type = static_cast<PacketType>(encoded[1]);
    decoded.flags = encoded[2];
    decoded.ttl = encoded[3];
    decoded.source_node = read_u16(encoded + 4);
    decoded.destination_node = read_u16(encoded + 6);
    decoded.next_hop_node = read_u16(encoded + 8);
    std::copy(encoded + 10, encoded + 26, decoded.message_id.begin());
    std::copy(encoded + 26, encoded + 34, decoded.sender_hash.begin());
    std::copy(encoded + 34, encoded + 42, decoded.recipient_hash.begin());

    const auto decoded_payload_length = read_u16(encoded + 42);
    if (!valid_header(decoded) || decoded_payload_length > kMaxPayloadSize) {
        return false;
    }

    header = decoded;
    payload_length = decoded_payload_length;
    return true;
}

bool make_custody_ack(
    const Header& received,
    std::uint16_t local_node_id,
    Header& acknowledgement) {
    if (local_node_id == 0 || received.version != kVersion2 ||
        (received.type != PacketType::Data &&
         received.type != PacketType::DeliveryAcknowledgement) ||
        received.flags != 0 || received.ttl != 1 ||
        received.source_node == 0 || received.source_node == local_node_id ||
        received.destination_node != local_node_id ||
        received.next_hop_node != local_node_id) {
        return false;
    }

    Header created{};
    created.version = kVersion2;
    created.type = PacketType::CustodyAcknowledgement;
    created.ttl = 1;
    created.source_node = local_node_id;
    created.destination_node = received.source_node;
    created.next_hop_node = received.source_node;
    created.message_id = received.message_id;
    created.sender_hash = received.recipient_hash;
    created.recipient_hash = received.sender_hash;
    acknowledgement = created;
    return true;
}

}  // namespace mesh::protocol
