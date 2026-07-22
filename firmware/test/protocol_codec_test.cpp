#include "mesh/protocol.hpp"

#include <array>
#include <cassert>
#include <cstdint>
#include <fstream>
#include <string>

using mesh::protocol::Header;
using mesh::protocol::PacketType;

namespace {

std::uint8_t decode_nibble(char encoded) {
    if (encoded >= '0' && encoded <= '9') {
        return static_cast<std::uint8_t>(encoded - '0');
    }
    if (encoded >= 'a' && encoded <= 'f') {
        return static_cast<std::uint8_t>(encoded - 'a' + 10);
    }
    assert(false && "shared header vector contains non-hexadecimal text");
    return 0;
}

std::array<std::uint8_t, mesh::protocol::kHeaderSize> load_shared_header() {
    std::ifstream input("protocol/testdata/header_v2.hex");
    assert(input && "shared header vector is missing");
    std::string encoded;
    input >> encoded;
    assert(encoded.size() == mesh::protocol::kHeaderSize * 2);

    std::array<std::uint8_t, mesh::protocol::kHeaderSize> decoded{};
    for (std::size_t index = 0; index < decoded.size(); ++index) {
        decoded[index] = static_cast<std::uint8_t>(
            (decode_nibble(encoded[index * 2]) << 4U) |
            decode_nibble(encoded[index * 2 + 1]));
    }
    return decoded;
}

}  // namespace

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

    const auto golden_header = load_shared_header();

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
