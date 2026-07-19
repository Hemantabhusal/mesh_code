#include "mesh/protocol.hpp"

#include <array>
#include <cassert>
#include <cstdint>

using mesh::protocol::Header;
using mesh::protocol::PacketType;

int main() {
    Header expected{};
    expected.version = mesh::protocol::kVersion1;
    expected.type = PacketType::Data;
    expected.flags = mesh::protocol::kFlagAckRequested;
    expected.ttl = 2;
    expected.source_node = 0x0102;
    expected.destination_node = 0x0304;
    expected.next_hop_node = 0x0506;
    expected.message_id[0] = 0xaa;
    expected.message_id[15] = 0xbb;
    expected.recipient_hash[0] = 0xcc;
    expected.recipient_hash[7] = 0xdd;

    std::array<std::uint8_t, mesh::protocol::kHeaderSize> encoded{};
    assert(mesh::protocol::encode_header(expected, 42, encoded.data(), encoded.size()));
    assert(encoded[4] == 0x01 && encoded[5] == 0x02);
    assert(encoded[34] == 0x00 && encoded[35] == 42);

    Header decoded{};
    std::uint16_t payload_length = 0;
    assert(mesh::protocol::decode_header(encoded.data(), encoded.size(), decoded, payload_length));
    assert(decoded == expected);
    assert(payload_length == 42);

    assert(!mesh::protocol::encode_header(
        expected,
        mesh::protocol::kMaxPayloadSize + 1,
        encoded.data(),
        encoded.size()));
}
