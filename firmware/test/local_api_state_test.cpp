#include "mesh/local_api_state.hpp"
#include "mesh/protocol.hpp"

#include <algorithm>
#include <array>
#include <cassert>
#include <cstddef>
#include <cstdint>

using mesh::local_api::LocalApiState;
using mesh::local_api::SessionToken;
using mesh::local_api::SubmitResult;

namespace {

using UserHash = std::array<std::uint8_t, 8>;

constexpr UserHash kUserA{0x10, 0x11, 0x12, 0x13, 0x14, 0x15, 0x16, 0x17};
constexpr UserHash kUserB{0x20, 0x21, 0x22, 0x23, 0x24, 0x25, 0x26, 0x27};
constexpr SessionToken kTokenA{{
    0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08,
    0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x0e, 0x0f, 0x10,
}};
constexpr SessionToken kTokenB{{
    0x21, 0x22, 0x23, 0x24, 0x25, 0x26, 0x27, 0x28,
    0x29, 0x2a, 0x2b, 0x2c, 0x2d, 0x2e, 0x2f, 0x30,
}};
constexpr SessionToken kReplacementToken{{
    0x31, 0x32, 0x33, 0x34, 0x35, 0x36, 0x37, 0x38,
    0x39, 0x3a, 0x3b, 0x3c, 0x3d, 0x3e, 0x3f, 0x40,
}};

std::size_t make_packet(
    const UserHash& sender,
    std::array<std::uint8_t, mesh::protocol::kMaxPacketSize>& encoded,
    std::uint8_t marker = 0x42) {
    mesh::protocol::Header header{};
    header.version = mesh::protocol::kVersion2;
    header.type = mesh::protocol::PacketType::Data;
    header.ttl = 1;
    header.source_node = 1;
    header.destination_node = 2;
    header.next_hop_node = 2;
    header.message_id[0] = marker;
    header.sender_hash = sender;
    header.recipient_hash = kUserB;

    constexpr std::uint16_t payload_length = 3;
    assert(mesh::protocol::encode_header(
        header, payload_length, encoded.data(), encoded.size()));
    encoded[mesh::protocol::kHeaderSize] = marker;
    encoded[mesh::protocol::kHeaderSize + 1] = 0xaa;
    encoded[mesh::protocol::kHeaderSize + 2] = 0xbb;
    return mesh::protocol::kHeaderSize + payload_length;
}

}  // namespace

int main() {
    {
        LocalApiState state;
        assert(state.register_client(kUserA, kTokenA));
        assert(state.registered_count() == 1);
        assert(state.authorized(kTokenA));

        SessionToken unknown{};
        unknown.bytes[0] = 0xff;
        assert(!state.authorized(unknown));

        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> packet{};
        const auto length = make_packet(kUserA, packet);
        assert(state.submit(kTokenA, packet.data(), length) == SubmitResult::Accepted);
        assert(state.queued_count() == 1);

        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> drained{};
        std::size_t drained_length = 0;
        assert(state.pop_outbound(drained.data(), drained.size(), drained_length));
        assert(drained_length == length);
        assert(std::equal(packet.begin(), packet.begin() + length, drained.begin()));
        assert(state.queued_count() == 0);
    }

    {
        LocalApiState state;
        assert(state.register_client(kUserA, kTokenA));
        assert(state.register_client(kUserA, kReplacementToken));
        assert(state.registered_count() == 1);

        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> packet{};
        const auto length = make_packet(kUserA, packet);
        assert(state.submit(kTokenA, packet.data(), length) == SubmitResult::Unauthorized);
        assert(state.submit(kReplacementToken, packet.data(), length) == SubmitResult::Accepted);
    }

    {
        LocalApiState state;
        assert(state.register_client(kUserA, kTokenA));
        assert(state.register_client(kUserB, kTokenB));
        assert(state.registered_count() == mesh::local_api::kMaximumRegisteredClients);

        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> packet{};
        const auto length = make_packet(kUserA, packet);
        assert(state.submit(kTokenB, packet.data(), length) == SubmitResult::InvalidPacket);

        SessionToken unknown{};
        unknown.bytes[0] = 0xff;
        assert(state.submit(unknown, packet.data(), length) == SubmitResult::Unauthorized);
        assert(state.submit(kTokenA, packet.data(), mesh::protocol::kHeaderSize - 1) ==
               SubmitResult::InvalidPacket);

        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize + 1> oversized{};
        assert(state.submit(kTokenA, oversized.data(), oversized.size()) ==
               SubmitResult::InvalidPacket);
    }

    {
        LocalApiState state;
        assert(state.register_client(kUserA, kTokenA));
        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> packet{};
        for (std::size_t index = 0;
             index < mesh::local_api::kVolatileOutboundCapacity;
             ++index) {
            const auto length = make_packet(kUserA, packet, static_cast<std::uint8_t>(index));
            assert(state.submit(kTokenA, packet.data(), length) == SubmitResult::Accepted);
        }
        const auto length = make_packet(kUserA, packet, 0xfe);
        assert(state.submit(kTokenA, packet.data(), length) == SubmitResult::QueueFull);
    }
}
