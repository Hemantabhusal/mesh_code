#include "mesh/protocol.hpp"

#include <array>
#include <cassert>
#include <cstdint>

using mesh::protocol::Header;
using mesh::protocol::PacketType;

int main() {
    Header expected{};
    expected.version = mesh::protocol::kVersion2;
    expected.type = PacketType::Data;
    expected.flags = mesh::protocol::kFlagAckRequested;
    expected.ttl = 2;
    expected.source_node = 0x0102;
    expected.destination_node = 0x0304;
    expected.next_hop_node = 0x0506;
    for (std::size_t index = 0; index < expected.message_id.size(); ++index) {
        expected.message_id[index] = static_cast<std::uint8_t>(index);
    }
    for (std::size_t index = 0; index < expected.sender_hash.size(); ++index) {
        expected.sender_hash[index] = static_cast<std::uint8_t>(0xa0U + index);
        expected.recipient_hash[index] = static_cast<std::uint8_t>(0xb0U + index);
    }

    constexpr std::array<std::uint8_t, 44> golden_header{
        0x02, 0x01, 0x01, 0x02, 0x01, 0x02, 0x03, 0x04,
        0x05, 0x06, 0x00, 0x01, 0x02, 0x03, 0x04, 0x05,
        0x06, 0x07, 0x08, 0x09, 0x0a, 0x0b, 0x0c, 0x0d,
        0x0e, 0x0f, 0xa0, 0xa1, 0xa2, 0xa3, 0xa4, 0xa5,
        0xa6, 0xa7, 0xb0, 0xb1, 0xb2, 0xb3, 0xb4, 0xb5,
        0xb6, 0xb7, 0x00, 0x2a,
    };

    static_assert(mesh::protocol::kHeaderSize == 44);
    static_assert(mesh::protocol::kMaxPacketSize == 220);

    std::array<std::uint8_t, mesh::protocol::kHeaderSize> encoded{};
    assert(mesh::protocol::encode_header(expected, 42, encoded.data(), encoded.size()));
    assert(encoded == golden_header);

    Header decoded{};
    std::uint16_t payload_length = 0;
    assert(mesh::protocol::decode_header(encoded.data(), encoded.size(), decoded, payload_length));
    assert(decoded == expected);
    assert(payload_length == 42);

    expected.type = PacketType::CustodyAcknowledgement;
    assert(mesh::protocol::encode_header(expected, 0, encoded.data(), encoded.size()));

    assert(!mesh::protocol::encode_header(
        expected,
        mesh::protocol::kMaxPayloadSize + 1,
        encoded.data(),
        encoded.size()));

    Header data{};
    data.version = mesh::protocol::kVersion2;
    data.type = PacketType::Data;
    data.ttl = 1;
    data.source_node = 1;
    data.destination_node = 4;
    data.next_hop_node = 4;
    data.message_id[0] = 0x42;
    data.sender_hash[0] = 0xa1;
    data.recipient_hash[0] = 0xb4;

    Header custody{};
    assert(mesh::protocol::make_custody_ack(data, 4, custody));
    assert(custody.version == mesh::protocol::kVersion2);
    assert(custody.type == PacketType::CustodyAcknowledgement);
    assert(custody.ttl == 1 && custody.flags == 0);
    assert(custody.source_node == 4 && custody.destination_node == 1 &&
           custody.next_hop_node == 1);
    assert(custody.message_id == data.message_id);
    assert(custody.sender_hash == data.recipient_hash);
    assert(custody.recipient_hash == data.sender_hash);

    data.destination_node = 3;
    assert(!mesh::protocol::make_custody_ack(data, 4, custody));
    data.destination_node = 4;
    data.type = PacketType::CustodyAcknowledgement;
    assert(!mesh::protocol::make_custody_ack(data, 4, custody));
}
