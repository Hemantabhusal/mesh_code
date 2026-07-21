#include "mesh/local_api_state.hpp"
#include "mesh/protocol.hpp"

#include <algorithm>
#include <array>
#include <cassert>
#include <cstddef>
#include <cstdint>

using mesh::local_api::InboxResult;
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

struct PacketFields {
    UserHash sender{kUserA};
    UserHash recipient{kUserB};
    std::uint16_t source_node{1};
    std::uint16_t destination_node{4};
    std::uint16_t next_hop_node{4};
    std::uint8_t ttl{1};
    mesh::protocol::PacketType type{mesh::protocol::PacketType::Data};
};

std::size_t make_packet(
    const PacketFields& fields,
    std::array<std::uint8_t, mesh::protocol::kMaxPacketSize>& encoded,
    std::uint8_t marker = 0x42) {
    mesh::protocol::Header header{};
    header.version = mesh::protocol::kVersion2;
    header.type = fields.type;
    header.ttl = fields.ttl;
    header.source_node = fields.source_node;
    header.destination_node = fields.destination_node;
    header.next_hop_node = fields.next_hop_node;
    header.message_id[0] = marker;
    header.sender_hash = fields.sender;
    header.recipient_hash = fields.recipient;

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
        LocalApiState state(1);
        assert(state.register_client(kUserA, kTokenA));
        assert(state.registered_count() == 1);
        assert(state.authorized(kTokenA));

        SessionToken unknown{};
        unknown.bytes[0] = 0xff;
        assert(!state.authorized(unknown));

        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> packet{};
        const auto length = make_packet(PacketFields{}, packet);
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
        LocalApiState state(1);
        assert(state.register_client(kUserA, kTokenA));
        assert(state.register_client(kUserA, kReplacementToken));
        assert(state.registered_count() == 1);

        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> packet{};
        const auto length = make_packet(PacketFields{}, packet);
        assert(state.submit(kTokenA, packet.data(), length) == SubmitResult::Unauthorized);
        assert(state.submit(kReplacementToken, packet.data(), length) == SubmitResult::Accepted);
    }

    {
        LocalApiState state(1);
        assert(state.register_client(kUserA, kTokenA));
        assert(state.register_client(kUserB, kTokenB));
        assert(state.registered_count() == mesh::local_api::kMaximumRegisteredClients);

        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> packet{};
        const auto length = make_packet(PacketFields{}, packet);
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
        LocalApiState state(1);
        assert(state.register_client(kUserA, kTokenA));
        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> packet{};
        for (std::size_t index = 0;
             index < mesh::local_api::kVolatileOutboundCapacity;
             ++index) {
            const auto length = make_packet(
                PacketFields{}, packet, static_cast<std::uint8_t>(index));
            assert(state.submit(kTokenA, packet.data(), length) == SubmitResult::Accepted);
        }
        const auto length = make_packet(PacketFields{}, packet, 0xfe);
        assert(state.submit(kTokenA, packet.data(), length) == SubmitResult::QueueFull);
    }

    {
        LocalApiState state(1);
        assert(state.register_client(kUserA, kTokenA));
        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> packet{};

        auto fields = PacketFields{};
        fields.source_node = 2;
        auto length = make_packet(fields, packet);
        assert(state.submit(kTokenA, packet.data(), length) == SubmitResult::InvalidPacket);

        fields = PacketFields{};
        fields.destination_node = 1;
        fields.next_hop_node = 1;
        length = make_packet(fields, packet);
        assert(state.submit(kTokenA, packet.data(), length) == SubmitResult::InvalidPacket);

        fields = PacketFields{};
        fields.next_hop_node = 2;
        length = make_packet(fields, packet);
        assert(state.submit(kTokenA, packet.data(), length) == SubmitResult::InvalidPacket);

        fields = PacketFields{};
        fields.ttl = 2;
        length = make_packet(fields, packet);
        assert(state.submit(kTokenA, packet.data(), length) == SubmitResult::InvalidPacket);

        fields = PacketFields{};
        fields.type = mesh::protocol::PacketType::Hello;
        length = make_packet(fields, packet);
        assert(state.submit(kTokenA, packet.data(), length) == SubmitResult::InvalidPacket);
    }

    {
        LocalApiState destination(4);
        assert(destination.register_client(kUserB, kTokenB));
        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> packet{};
        const auto length = make_packet(PacketFields{}, packet);
        assert(destination.accept_inbound(packet.data(), length) == InboxResult::Accepted);
        assert(destination.inbox_count() == 1);

        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> pulled{};
        std::size_t pulled_length = 0;
        assert(!destination.pop_inbound(
            kTokenA, pulled.data(), pulled.size(), pulled_length));
        assert(destination.pop_inbound(
            kTokenB, pulled.data(), pulled.size(), pulled_length));
        assert(pulled_length == length);
        assert(std::equal(packet.begin(), packet.begin() + length, pulled.begin()));
        assert(destination.inbox_count() == 0);
    }

    {
        LocalApiState destination(4);
        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> packet{};

        auto fields = PacketFields{};
        fields.destination_node = 2;
        fields.next_hop_node = 2;
        auto length = make_packet(fields, packet);
        assert(destination.accept_inbound(packet.data(), length) == InboxResult::NotForNode);

        fields = PacketFields{};
        fields.source_node = 4;
        length = make_packet(fields, packet);
        assert(destination.accept_inbound(packet.data(), length) == InboxResult::InvalidPacket);
        assert(destination.accept_inbound(
                   packet.data(), mesh::protocol::kHeaderSize - 1) ==
               InboxResult::InvalidPacket);
    }

    {
        LocalApiState destination(4);
        assert(destination.register_client(kUserA, kTokenA));
        assert(destination.register_client(kUserB, kTokenB));
        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> packet{};

        auto fields = PacketFields{};
        fields.recipient = kUserA;
        const auto user_a_length = make_packet(fields, packet, 0xa1);
        assert(destination.accept_inbound(packet.data(), user_a_length) ==
               InboxResult::Accepted);

        fields.recipient = kUserB;
        const auto user_b_length = make_packet(fields, packet, 0xb1);
        assert(destination.accept_inbound(packet.data(), user_b_length) ==
               InboxResult::Accepted);

        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> pulled{};
        std::size_t pulled_length = 0;
        assert(destination.pop_inbound(
            kTokenB, pulled.data(), pulled.size(), pulled_length));
        assert(pulled[mesh::protocol::kHeaderSize] == 0xb1);
        assert(destination.pop_inbound(
            kTokenA, pulled.data(), pulled.size(), pulled_length));
        assert(pulled[mesh::protocol::kHeaderSize] == 0xa1);
    }

    {
        LocalApiState destination(4);
        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> packet{};
        for (std::size_t index = 0;
             index < mesh::local_api::kVolatileInboundCapacity;
             ++index) {
            const auto length = make_packet(
                PacketFields{}, packet, static_cast<std::uint8_t>(index));
            assert(destination.accept_inbound(packet.data(), length) ==
                   InboxResult::Accepted);
        }
        const auto length = make_packet(PacketFields{}, packet, 0xfe);
        assert(destination.accept_inbound(packet.data(), length) ==
               InboxResult::QueueFull);
    }
}
