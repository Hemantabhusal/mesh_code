#include "mesh/local_api_state.hpp"
#include "mesh/protocol.hpp"
#include "mesh/sha256.hpp"

#include <algorithm>
#include <array>
#include <cassert>
#include <cstddef>
#include <cstdint>
#include <cstring>
#include <vector>

using mesh::local_api::InboxResult;
using mesh::local_api::LocalApiState;
using mesh::local_api::LoadResult;
using mesh::local_api::RemoveResult;
using mesh::local_api::SessionToken;
using mesh::local_api::StatePersistence;
using mesh::local_api::SubmitResult;
using mesh::local_api::TransportState;

namespace {

using UserHash = std::array<std::uint8_t, 8>;

constexpr UserHash kUserA{0x10, 0x11, 0x12, 0x13, 0x14, 0x15, 0x16, 0x17};
constexpr UserHash kUserB{0x20, 0x21, 0x22, 0x23, 0x24, 0x25, 0x26, 0x27};
constexpr UserHash kUserC{0x30, 0x31, 0x32, 0x33, 0x34, 0x35, 0x36, 0x37};
constexpr UserHash kUserD{0x40, 0x41, 0x42, 0x43, 0x44, 0x45, 0x46, 0x47};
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
constexpr SessionToken kTokenC{{
    0x41, 0x42, 0x43, 0x44, 0x45, 0x46, 0x47, 0x48,
    0x49, 0x4a, 0x4b, 0x4c, 0x4d, 0x4e, 0x4f, 0x50,
}};
constexpr SessionToken kTokenD{{
    0x51, 0x52, 0x53, 0x54, 0x55, 0x56, 0x57, 0x58,
    0x59, 0x5a, 0x5b, 0x5c, 0x5d, 0x5e, 0x5f, 0x60,
}};

// SHA-256(0x00..0x1f)[:8] and SHA-256(0xa0..0xbf)[:8].
constexpr UserHash kHashA{0x63, 0x0d, 0xcd, 0x29, 0x66, 0xc4, 0x33, 0x66};
constexpr UserHash kHashB{0x00, 0xe9, 0x88, 0x67, 0x7e, 0xec, 0xf9, 0x4c};

struct PacketFields {
    UserHash sender{kUserA};
    UserHash recipient{kUserB};
    std::uint16_t source_node{1};
    std::uint16_t destination_node{4};
    std::uint16_t next_hop_node{4};
    std::uint8_t ttl{1};
    mesh::protocol::PacketType type{mesh::protocol::PacketType::Data};
};

class MemoryPersistence final : public StatePersistence {
  public:
    LoadResult load(
        std::uint8_t* output,
        std::size_t capacity,
        std::size_t& length) override {
        if (load_error) {
            return LoadResult::Error;
        }
        if (bytes.empty()) {
            length = 0;
            return LoadResult::NotFound;
        }
        if (output == nullptr || capacity < bytes.size()) {
            return LoadResult::Error;
        }
        std::copy(bytes.begin(), bytes.end(), output);
        length = bytes.size();
        return LoadResult::Loaded;
    }

    bool save(const std::uint8_t* input, std::size_t length) override {
        if (save_error || input == nullptr) {
            return false;
        }
        bytes.assign(input, input + length);
        ++save_count;
        return true;
    }

    std::vector<std::uint8_t> bytes{};
    bool load_error{};
    bool save_error{};
    std::size_t save_count{};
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

std::size_t make_custody_ack(
    std::array<std::uint8_t, mesh::protocol::kMaxPacketSize>& encoded,
    std::uint8_t marker = 0x42) {
    mesh::protocol::Header header{};
    header.version = mesh::protocol::kVersion2;
    header.type = mesh::protocol::PacketType::CustodyAcknowledgement;
    header.ttl = 1;
    header.source_node = 4;
    header.destination_node = 1;
    header.next_hop_node = 1;
    header.message_id[0] = marker;
    header.sender_hash = kUserB;
    header.recipient_hash = kUserA;
    assert(mesh::protocol::encode_header(
        header, 0, encoded.data(), encoded.size()));
    return mesh::protocol::kHeaderSize;
}

std::size_t make_discovery_packet(
    mesh::protocol::PacketType type,
    std::uint16_t source_node,
    std::uint16_t destination_node,
    const UserHash& sender,
    const UserHash& recipient,
    const std::array<std::uint8_t, 32>& public_key,
    const UserHash& user_hash,
    std::uint8_t nonce_marker,
    const char* label,
    std::array<std::uint8_t, mesh::protocol::kMaxPacketSize>& encoded) {
    const std::size_t label_length = std::strlen(label);
    const std::size_t payload_length = 2 + label_length + 32 + 8 + 16;
    mesh::protocol::Header header{};
    header.version = mesh::protocol::kVersion2;
    header.type = type;
    header.ttl = 1;
    header.source_node = source_node;
    header.destination_node = destination_node;
    header.next_hop_node = destination_node;
    for (std::size_t index = 0; index < header.message_id.size(); ++index) {
        header.message_id[index] = static_cast<std::uint8_t>(nonce_marker + index);
    }
    header.sender_hash = sender;
    header.recipient_hash = recipient;
    assert(mesh::protocol::encode_header(
        header, static_cast<std::uint16_t>(payload_length),
        encoded.data(), encoded.size()));
    std::uint8_t* payload = encoded.data() + mesh::protocol::kHeaderSize;
    payload[0] = 1;
    payload[1] = static_cast<std::uint8_t>(label_length);
    std::memcpy(payload + 2, label, label_length);
    std::memcpy(payload + 2 + label_length, public_key.data(), 32);
    std::memcpy(payload + 2 + label_length + 32, user_hash.data(), 8);
    for (std::size_t index = 0; index < 16; ++index) {
        payload[2 + label_length + 40 + index] =
            static_cast<std::uint8_t>(nonce_marker + 0x40 + index);
    }
    return mesh::protocol::kHeaderSize + payload_length;
}

std::array<std::uint8_t, 32> discovery_public_key_a() {
    std::array<std::uint8_t, 32> key{};
    for (std::size_t index = 0; index < key.size(); ++index) {
        key[index] = static_cast<std::uint8_t>(index);
    }
    return key;
}

std::array<std::uint8_t, 32> discovery_public_key_b() {
    std::array<std::uint8_t, 32> key{};
    for (std::size_t index = 0; index < key.size(); ++index) {
        key[index] = static_cast<std::uint8_t>(0xa0 + index);
    }
    return key;
}

std::uint16_t test_read_u16(const std::uint8_t* input) {
    return static_cast<std::uint16_t>(
        (static_cast<std::uint16_t>(input[0]) << 8U) | input[1]);
}

void test_put_u32(std::uint8_t* output, std::uint32_t value) {
    output[0] = static_cast<std::uint8_t>(value >> 24U);
    output[1] = static_cast<std::uint8_t>(value >> 16U);
    output[2] = static_cast<std::uint8_t>(value >> 8U);
    output[3] = static_cast<std::uint8_t>(value);
}

std::uint32_t test_crc32(const std::uint8_t* data, std::size_t length) {
    std::uint32_t crc = 0xffffffffU;
    for (std::size_t index = 0; index < length; ++index) {
        crc ^= data[index];
        for (std::uint8_t bit = 0; bit < 8; ++bit) {
            const auto mask = static_cast<std::uint32_t>(
                -static_cast<std::int32_t>(crc & 1U));
            crc = (crc >> 1U) ^ (0xedb88320U & mask);
        }
    }
    return ~crc;
}

}  // namespace

int main() {
    {
        MemoryPersistence persistence;
        LocalApiState state(1, &persistence);
        assert(state.begin());
        assert(state.register_client(kUserA, kTokenA));

        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> packet{};
        const auto length = make_packet(PacketFields{}, packet);
        assert(state.submit(kTokenA, packet.data(), length) == SubmitResult::Accepted);
        assert(persistence.save_count == 1);

        LocalApiState restored(1, &persistence);
        assert(restored.begin());
        assert(restored.queued_count() == 1);
        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> due{};
        std::size_t due_length = 0;
        assert(restored.next_outbound(0, due.data(), due.size(), due_length));
        assert(due_length == length);
        assert(std::equal(packet.begin(), packet.begin() + length, due.begin()));
    }

    {
        MemoryPersistence persistence;
        LocalApiState state(1, &persistence);
        assert(state.begin());
        assert(state.register_client(kUserA, kTokenA));
        persistence.save_error = true;

        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> packet{};
        const auto length = make_packet(PacketFields{}, packet);
        assert(state.submit(kTokenA, packet.data(), length) == SubmitResult::StorageError);
        assert(state.queued_count() == 0);
    }

    {
        MemoryPersistence persistence;
        LocalApiState state(1, &persistence);
        assert(state.begin());
        assert(state.register_client(kUserA, kTokenA));

        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> packet{};
        auto fields = PacketFields{};
        fields.type = mesh::protocol::PacketType::DeliveryAcknowledgement;
        const auto length = make_packet(fields, packet, 0x43);
        assert(state.submit(kTokenA, packet.data(), length) == SubmitResult::Accepted);
        mesh::local_api::MessageId message_id{};
        std::copy(packet.begin() + 10, packet.begin() + 26, message_id.begin());
        for (std::uint8_t attempt = 0;
             attempt < mesh::local_api::kFastRetryAttempts;
             ++attempt) {
            assert(state.record_outbound_attempt(
                mesh::protocol::PacketType::DeliveryAcknowledgement,
                message_id,
                static_cast<std::uint32_t>(attempt) * 30000U,
                false,
                0));
        }
        assert(state.queued_count() == 1);
        assert(state.record_outbound_attempt(
            mesh::protocol::PacketType::DeliveryAcknowledgement,
            message_id,
            mesh::local_api::kOutboundRetentionMs,
            false,
            0));
        assert(state.queued_count() == 1);
        std::size_t due_length = 0;
        assert(!state.next_outbound(
            mesh::local_api::kOutboundRetentionMs +
                mesh::local_api::kSlowRetryDelayMs - 1,
            packet.data(),
            packet.size(),
            due_length));
        assert(state.next_outbound(
            mesh::local_api::kOutboundRetentionMs +
                mesh::local_api::kSlowRetryDelayMs,
            packet.data(),
            packet.size(),
            due_length));

        LocalApiState restored(1, &persistence);
        assert(restored.begin());
        assert(restored.queued_count() == 1);
    }

    {
        MemoryPersistence persistence;
        LocalApiState destination(4, &persistence);
        assert(destination.begin());
        assert(destination.register_client(kUserB, kTokenB));

        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> packet{};
        const auto length = make_packet(PacketFields{}, packet);
        assert(destination.accept_inbound(packet.data(), length) == InboxResult::Accepted);
        assert(destination.accept_inbound(packet.data(), length) == InboxResult::Duplicate);
        assert(destination.inbox_count() == 1);

        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> pulled{};
        std::size_t pulled_length = 0;
        assert(destination.read_inbound(
            kTokenB, 0, pulled.data(), pulled.size(), pulled_length));
        assert(destination.inbox_count() == 1);
        assert(destination.acknowledge_inbound(
                   kTokenB,
                   mesh::protocol::PacketType::Data,
                   1,
                   mesh::protocol::Header{mesh::protocol::kVersion2,
                                          mesh::protocol::PacketType::Data,
                                          0,
                                          1,
                                          1,
                                          4,
                                          4,
                                          {0x42},
                                          kUserA,
                                          kUserB}
                       .message_id) == RemoveResult::Removed);
        assert(destination.inbox_count() == 0);

        LocalApiState restored(4, &persistence);
        assert(restored.begin());
        assert(restored.inbox_count() == 0);
    }

    {
        MemoryPersistence persistence;
        LocalApiState state(1, &persistence);
        assert(state.begin());
        assert(state.register_client(kUserA, kTokenA));

        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> packet{};
        const auto length = make_packet(PacketFields{}, packet);
        assert(state.submit(kTokenA, packet.data(), length) == SubmitResult::Accepted);

        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> due{};
        std::size_t due_length = 0;
        assert(state.next_outbound(100, due.data(), due.size(), due_length));
        mesh::local_api::MessageId message_id{};
        std::copy(packet.begin() + 10, packet.begin() + 26, message_id.begin());
        assert(state.record_outbound_attempt(
            mesh::protocol::PacketType::Data, message_id, 100, true, 250));
        assert(!state.next_outbound(1349, due.data(), due.size(), due_length));
        assert(state.next_outbound(1350, due.data(), due.size(), due_length));

        mesh::local_api::OutboxStatus status{};
        assert(state.outbox_statuses(kTokenA, &status, 1) == 1);
        assert(status.state == TransportState::Transmitting);
    }

    {
        MemoryPersistence persistence;
        LocalApiState state(1, &persistence);
        assert(state.begin());
        assert(state.register_client(kUserA, kTokenA));

        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> packet{};
        const auto length = make_packet(PacketFields{}, packet);
        assert(state.submit(kTokenA, packet.data(), length) == SubmitResult::Accepted);
        mesh::local_api::MessageId message_id{};
        std::copy(packet.begin() + 10, packet.begin() + 26, message_id.begin());

        std::uint32_t now_ms = 0;
        for (std::uint8_t attempt = 0;
             attempt < mesh::local_api::kFastRetryAttempts;
             ++attempt) {
            assert(state.record_outbound_attempt(
                mesh::protocol::PacketType::Data,
                message_id,
                now_ms,
                false,
                0));
            now_ms += 30000U;
        }
        const auto last_attempt_ms = now_ms - 30000U;
        std::size_t due_length = 0;
        assert(!state.next_outbound(
            last_attempt_ms + mesh::local_api::kSlowRetryDelayMs - 1,
            packet.data(),
            packet.size(),
            due_length));
        assert(state.next_outbound(
            last_attempt_ms + mesh::local_api::kSlowRetryDelayMs,
            packet.data(),
            packet.size(),
            due_length));
    }

    {
        MemoryPersistence persistence;
        LocalApiState state(1, &persistence);
        assert(state.begin());
        assert(state.register_client(kUserA, kTokenA));

        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> packet{};
        const auto length = make_packet(PacketFields{}, packet);
        assert(state.submit(kTokenA, packet.data(), length) == SubmitResult::Accepted);
        const auto valid_snapshot = persistence.bytes;
        assert(!valid_snapshot.empty());

        persistence.bytes.back() ^= 0xff;
        LocalApiState corrupted(1, &persistence);
        assert(!corrupted.begin());

        persistence.bytes = valid_snapshot;
        persistence.bytes.pop_back();
        LocalApiState truncated(1, &persistence);
        assert(!truncated.begin());
    }

    {
        MemoryPersistence persistence;
        LocalApiState state(1, &persistence);
        assert(state.begin());
        assert(state.register_client(kUserA, kTokenA));

        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> packet{};
        const auto length = make_packet(PacketFields{}, packet);
        assert(state.submit(kTokenA, packet.data(), length) == SubmitResult::Accepted);

        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> custody{};
        const auto custody_length = make_custody_ack(custody);
        assert(state.accept_custody_ack(custody.data(), custody_length) ==
               mesh::local_api::CustodyResult::Accepted);

        mesh::local_api::OutboxStatus status{};
        assert(state.outbox_statuses(kTokenA, &status, 1) == 1);
        assert(status.state == TransportState::WaitingAcknowledgement);
        std::size_t due_length = 0;
        assert(!state.next_outbound(100000, packet.data(), packet.size(), due_length));

        assert(state.confirm_delivery(kTokenA, status.message_id) ==
               RemoveResult::Removed);
        assert(state.queued_count() == 0);
    }

    {
        MemoryPersistence persistence;
        LocalApiState state(1, &persistence);
        assert(state.begin());
        assert(state.register_client(kUserA, kTokenA));

        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> packet{};
        auto fields = PacketFields{};
        fields.type = mesh::protocol::PacketType::DeliveryAcknowledgement;
        const auto length = make_packet(fields, packet);
        assert(state.submit(kTokenA, packet.data(), length) == SubmitResult::Accepted);

        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> custody{};
        const auto custody_length = make_custody_ack(custody);
        assert(state.accept_custody_ack(custody.data(), custody_length) ==
               mesh::local_api::CustodyResult::Accepted);
        assert(state.queued_count() == 0);
    }

    {
        MemoryPersistence persistence;
        LocalApiState state(1, &persistence);
        assert(state.begin());
        assert(state.register_client(kUserA, kTokenA));

        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> packet{};
        const auto length = make_packet(PacketFields{}, packet);
        assert(state.submit(kTokenA, packet.data(), length) == SubmitResult::Accepted);
        mesh::local_api::MessageId message_id{};
        std::copy(packet.begin() + 10, packet.begin() + 26, message_id.begin());
        assert(state.record_outbound_attempt(
            mesh::protocol::PacketType::Data, message_id, 0, false, 0));
        assert(state.record_outbound_attempt(
            mesh::protocol::PacketType::Data,
            message_id,
            mesh::local_api::kOutboundRetentionMs - 1,
            false,
            0));

        mesh::local_api::OutboxStatus status{};
        assert(state.outbox_statuses(kTokenA, &status, 1) == 1);
        assert(status.state == TransportState::Transmitting);
        assert(state.record_outbound_attempt(
            mesh::protocol::PacketType::Data,
            message_id,
            mesh::local_api::kOutboundRetentionMs,
            false,
            0));

        assert(state.outbox_statuses(kTokenA, &status, 1) == 1);
        assert(status.state == TransportState::Expired);
        std::size_t due_length = 0;
        assert(!state.next_outbound(0xffffffffU, packet.data(), packet.size(), due_length));

        LocalApiState restored(1, &persistence);
        assert(restored.begin());
        assert(restored.register_client(kUserA, kTokenA));
        assert(restored.outbox_statuses(kTokenA, &status, 1) == 1);
        assert(status.state == TransportState::Expired);
        SessionToken unknown{};
        unknown.bytes[0] = 0xff;
        assert(restored.acknowledge_outbox(unknown, message_id) ==
               RemoveResult::Unauthorized);
        assert(restored.register_client(kUserB, kTokenB));
        assert(restored.acknowledge_outbox(kTokenB, message_id) ==
               RemoveResult::NotFound);
        persistence.save_error = true;
        assert(restored.acknowledge_outbox(kTokenA, message_id) ==
               RemoveResult::StorageError);
        assert(restored.queued_count() == 1);
        persistence.save_error = false;
        assert(restored.acknowledge_outbox(kTokenA, message_id) ==
               RemoveResult::Removed);
        assert(restored.queued_count() == 0);

        LocalApiState cleaned(1, &persistence);
        assert(cleaned.begin());
        assert(cleaned.queued_count() == 0);
    }

    {
        MemoryPersistence persistence;
        LocalApiState state(1, &persistence);
        assert(state.begin());
        assert(state.register_client(kUserA, kTokenA));

        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> packet{};
        const auto length = make_packet(PacketFields{}, packet, 0x61);
        assert(state.submit(kTokenA, packet.data(), length) == SubmitResult::Accepted);
        mesh::local_api::MessageId message_id{};
        std::copy(packet.begin() + 10, packet.begin() + 26, message_id.begin());
        assert(state.record_outbound_attempt(
            mesh::protocol::PacketType::Data, message_id, 0, false, 0));
        assert(state.record_outbound_attempt(
            mesh::protocol::PacketType::Data,
            message_id,
            mesh::local_api::kOutboundRetentionMs -
                mesh::local_api::kSlowRetryDelayMs,
            false,
            0));

        LocalApiState restored(1, &persistence);
        assert(restored.begin());
        assert(restored.register_client(kUserA, kTokenA));
        assert(restored.record_outbound_attempt(
            mesh::protocol::PacketType::Data,
            message_id,
            mesh::local_api::kSlowRetryDelayMs - 1,
            false,
            0));
        mesh::local_api::OutboxStatus status{};
        assert(restored.outbox_statuses(kTokenA, &status, 1) == 1);
        assert(status.state == TransportState::Transmitting);
        assert(restored.record_outbound_attempt(
            mesh::protocol::PacketType::Data,
            message_id,
            mesh::local_api::kSlowRetryDelayMs,
            false,
            0));
        assert(restored.outbox_statuses(kTokenA, &status, 1) == 1);
        assert(status.state == TransportState::Expired);
    }

    {
        MemoryPersistence persistence;
        LocalApiState state(1, &persistence);
        assert(state.begin());
        assert(state.register_client(kUserA, kTokenA));

        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> packet{};
        const auto length = make_packet(PacketFields{}, packet, 0x62);
        assert(state.submit(kTokenA, packet.data(), length) == SubmitResult::Accepted);
        const auto version_two = persistence.bytes;
        assert(version_two.size() >= 20);
        assert(version_two[4] == 2);
        assert(version_two[5] == 1 && version_two[6] == 0);
        const auto packet_length = static_cast<std::size_t>(
            test_read_u16(version_two.data() + 10));
        assert(packet_length == length);

        std::vector<std::uint8_t> version_one;
        version_one.insert(version_one.end(), version_two.begin(), version_two.begin() + 8);
        version_one[4] = 1;
        version_one.insert(
            version_one.end(), version_two.begin() + 8, version_two.begin() + 12);
        version_one.insert(
            version_one.end(),
            version_two.begin() + 16,
            version_two.begin() + 16 + packet_length);
        const auto checksum_offset = version_one.size();
        version_one.resize(checksum_offset + 4);
        test_put_u32(
            version_one.data() + checksum_offset,
            test_crc32(version_one.data(), checksum_offset));
        persistence.bytes = version_one;

        LocalApiState restored(1, &persistence);
        assert(restored.begin());
        assert(restored.register_client(kUserA, kTokenA));
        mesh::local_api::MessageId message_id{};
        std::copy(packet.begin() + 10, packet.begin() + 26, message_id.begin());
        assert(restored.record_outbound_attempt(
            mesh::protocol::PacketType::Data, message_id, 0, false, 0));
        assert(restored.record_outbound_attempt(
            mesh::protocol::PacketType::Data,
            message_id,
            mesh::local_api::kOutboundRetentionMs - 1,
            false,
            0));
        mesh::local_api::OutboxStatus status{};
        assert(restored.outbox_statuses(kTokenA, &status, 1) == 1);
        assert(status.state == TransportState::Transmitting);
    }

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
        assert(state.next_outbound(0, drained.data(), drained.size(), drained_length));
        assert(drained_length == length);
        assert(std::equal(packet.begin(), packet.begin() + length, drained.begin()));
        assert(state.queued_count() == 1);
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
        assert(state.register_client(kUserC, kTokenC));
        assert(state.registered_count() == mesh::local_api::kMaximumRegisteredClients);
        assert(!state.register_client(kUserD, kTokenD));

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

        auto fields = PacketFields{};
        const auto user_a_length = make_packet(fields, packet, 0xa2);
        assert(state.submit(kTokenA, packet.data(), user_a_length) ==
               SubmitResult::Accepted);

        fields.sender = kUserB;
        fields.recipient = kUserA;
        const auto user_b_length = make_packet(fields, packet, 0xb2);
        assert(state.submit(kTokenB, packet.data(), user_b_length) ==
               SubmitResult::Accepted);
        assert(state.queued_count() == 2);

        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> due{};
        std::size_t due_length = 0;
        assert(state.next_outbound(0, due.data(), due.size(), due_length));
        assert(due[mesh::protocol::kHeaderSize] == 0xa2);
        mesh::local_api::MessageId user_a_id{};
        user_a_id[0] = 0xa2;
        assert(state.record_outbound_attempt(
            mesh::protocol::PacketType::Data, user_a_id, 0, true, 0));
        assert(state.next_outbound(0, due.data(), due.size(), due_length));
        assert(due[mesh::protocol::kHeaderSize] == 0xb2);
    }

    {
        LocalApiState state(1);
        assert(state.register_client(kUserA, kTokenA));
        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> packet{};
        for (std::size_t index = 0;
             index < mesh::local_api::kPersistentOutboundCapacity;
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
        assert(!destination.read_inbound(
            kTokenA, 0, pulled.data(), pulled.size(), pulled_length));
        assert(destination.read_inbound(
            kTokenB, 0, pulled.data(), pulled.size(), pulled_length));
        assert(pulled_length == length);
        assert(std::equal(packet.begin(), packet.begin() + length, pulled.begin()));
        mesh::local_api::MessageId message_id{};
        std::copy(packet.begin() + 10, packet.begin() + 26, message_id.begin());
        assert(destination.acknowledge_inbound(
                   kTokenB,
                   mesh::protocol::PacketType::Data,
                   1,
                   message_id) == RemoveResult::Removed);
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

        mesh::local_api::MessageId user_a_id{};
        user_a_id[0] = 0xa1;
        mesh::local_api::MessageId user_b_id{};
        user_b_id[0] = 0xb1;
        assert(destination.acknowledge_inbound(
                   kTokenB,
                   mesh::protocol::PacketType::Data,
                   1,
                   user_a_id) == RemoveResult::NotFound);
        assert(destination.acknowledge_inbound(
                   kTokenA,
                   mesh::protocol::PacketType::Data,
                   1,
                   user_b_id) == RemoveResult::NotFound);
        assert(destination.inbox_count() == 2);

        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> pulled{};
        std::size_t pulled_length = 0;
        assert(destination.read_inbound(
            kTokenB, 0, pulled.data(), pulled.size(), pulled_length));
        assert(pulled[mesh::protocol::kHeaderSize] == 0xb1);
        assert(destination.read_inbound(
            kTokenA, 0, pulled.data(), pulled.size(), pulled_length));
        assert(pulled[mesh::protocol::kHeaderSize] == 0xa1);
        assert(destination.acknowledge_inbound(
                   kTokenA,
                   mesh::protocol::PacketType::Data,
                   1,
                   user_a_id) == RemoveResult::Removed);
        assert(destination.read_inbound(
            kTokenB, 0, pulled.data(), pulled.size(), pulled_length));
        assert(pulled[mesh::protocol::kHeaderSize] == 0xb1);
        assert(destination.acknowledge_inbound(
                   kTokenB,
                   mesh::protocol::PacketType::Data,
                   1,
                   user_b_id) == RemoveResult::Removed);
        assert(destination.inbox_count() == 0);
    }

    {
        LocalApiState destination(4);
        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> packet{};
        for (std::size_t index = 0;
             index < mesh::local_api::kPerUserInboxCapacity;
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

    {
        std::array<std::uint8_t, 32> digest{};
        mesh::crypto::sha256(nullptr, 0, digest);
        const std::array<std::uint8_t, 32> empty_expected{
            0xe3, 0xb0, 0xc4, 0x42, 0x98, 0xfc, 0x1c, 0x14, 0x9a, 0xfb, 0xf4,
            0xc8, 0x99, 0x6f, 0xb9, 0x24, 0x27, 0xae, 0x41, 0xe4, 0x64, 0x9b,
            0x93, 0x4c, 0xa4, 0x95, 0x99, 0x1b, 0x78, 0x52, 0xb8, 0x55};
        assert(digest == empty_expected);
        const auto* abc = reinterpret_cast<const std::uint8_t*>("abc");
        mesh::crypto::sha256(abc, 3, digest);
        const std::array<std::uint8_t, 32> abc_expected{
            0xba, 0x78, 0x16, 0xbf, 0x8f, 0x01, 0xcf, 0xea, 0x41, 0x41, 0x40,
            0xde, 0x5d, 0xae, 0x22, 0x23, 0xb0, 0x03, 0x61, 0xa3, 0x96, 0x17,
            0x7a, 0x9c, 0xb4, 0x10, 0xff, 0x61, 0xf2, 0x00, 0x15, 0xad};
        assert(digest == abc_expected);
    }

    {
        // Announce received while listening is stored ephemerally, deduped,
        // and invisible after the pairing window is disabled.
        MemoryPersistence persistence;
        LocalApiState state(4, &persistence);
        assert(state.begin());
        assert(state.register_client(kHashB, kTokenB));
        const UserHash zero_hash{};
        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> packet{};
        const auto length = make_discovery_packet(
            mesh::protocol::PacketType::ContactAnnounce,
            1, mesh::protocol::kBroadcastNodeId, kHashA, zero_hash,
            discovery_public_key_a(), kHashA, 0x11, "mesh-client-a", packet);
        assert(state.accept_discovery(packet.data(), length, 1000, -150) ==
               mesh::local_api::DiscoveryAcceptResult::NotListening);
        state.enable_discovery(1000);
        assert(state.accept_discovery(packet.data(), length, 1000, -150) ==
               mesh::local_api::DiscoveryAcceptResult::Accepted);
        assert(state.accept_discovery(packet.data(), length, 1100, -140) ==
               mesh::local_api::DiscoveryAcceptResult::Duplicate);
        assert(persistence.save_count == 0);

        std::array<mesh::local_api::DiscoveryPeer, 4> peers{};
        assert(state.discovery_peers(kTokenB, 1200, peers.data(), peers.size()) == 1);
        assert(peers[0].type == mesh::protocol::PacketType::ContactAnnounce);
        assert(peers[0].source_node == 1);
        assert(peers[0].user_hash == kHashA);
        assert(peers[0].public_key == discovery_public_key_a());
        assert(std::strcmp(peers[0].label.data(), "mesh-client-a") == 0);
        assert(peers[0].rssi_dbm_x10 == -140);

        auto tampered = packet;
        tampered[mesh::protocol::kHeaderSize + 2 + 13] ^= 0xff;
        assert(state.accept_discovery(tampered.data(), length, 1300, -150) ==
               mesh::local_api::DiscoveryAcceptResult::InvalidPacket);

        state.disable_discovery();
        assert(state.discovery_peers(kTokenB, 1400, peers.data(), peers.size()) == 0);
    }

    {
        // Outbound announce is queued RAM-only and sent exactly three times
        // with a scheduling gap, independent of the durable DATA queue.
        MemoryPersistence persistence;
        LocalApiState state(1, &persistence);
        assert(state.begin());
        assert(state.register_client(kHashA, kTokenA));
        const UserHash zero_hash{};
        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> packet{};
        const auto length = make_discovery_packet(
            mesh::protocol::PacketType::ContactAnnounce,
            1, mesh::protocol::kBroadcastNodeId, kHashA, zero_hash,
            discovery_public_key_a(), kHashA, 0x21, "mesh-client-a", packet);
        assert(state.submit_discovery_announce(
                   kTokenB, packet.data(), length, 0) ==
               mesh::local_api::DiscoverySubmitResult::Unauthorized);
        assert(state.submit_discovery_announce(
                   kTokenA, packet.data(), length, 0) ==
               mesh::local_api::DiscoverySubmitResult::Accepted);
        assert(persistence.save_count == 0);
        assert(state.queued_count() == 0);

        mesh::local_api::MessageId message_id{};
        std::copy(packet.begin() + 10, packet.begin() + 26, message_id.begin());
        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> due{};
        std::size_t due_length = 0;
        for (std::uint32_t attempt = 0; attempt < 3; ++attempt) {
            const auto now = attempt * 600U;
            assert(state.next_discovery_outbound(
                now, due.data(), due.size(), due_length));
            assert(due_length == length);
            assert(state.record_discovery_attempt(
                mesh::protocol::PacketType::ContactAnnounce, message_id, now,
                true, 0));
            assert(!state.next_discovery_outbound(
                now, due.data(), due.size(), due_length));
        }
        assert(!state.next_discovery_outbound(
            100000, due.data(), due.size(), due_length));
    }

    {
        // Accept packets are unicast to the announcer node and, on the
        // announcer's node, visible only to the addressed local client.
        LocalApiState state(1);
        assert(state.register_client(kHashA, kTokenA));
        assert(state.register_client(kUserC, kTokenC));
        state.enable_discovery(5000);
        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> packet{};
        const auto length = make_discovery_packet(
            mesh::protocol::PacketType::ContactAccept,
            4, 1, kHashB, kHashA,
            discovery_public_key_b(), kHashB, 0x31, "mesh-client-z", packet);
        assert(state.accept_discovery(packet.data(), length, 5000, -120) ==
               mesh::local_api::DiscoveryAcceptResult::Accepted);
        std::array<mesh::local_api::DiscoveryPeer, 4> peers{};
        assert(state.discovery_peers(kTokenA, 5100, peers.data(), peers.size()) == 1);
        assert(peers[0].type == mesh::protocol::PacketType::ContactAccept);
        assert(state.discovery_peers(kTokenC, 5100, peers.data(), peers.size()) == 0);
        assert(state.discovery_peers(kTokenA, 5000 + mesh::local_api::kDiscoveryWindowMs,
                                     peers.data(), peers.size()) == 0);
    }

    {
        // Accept submission requires an active pairing window and queues
        // exactly two transmissions.
        LocalApiState state(4);
        assert(state.register_client(kHashB, kTokenB));
        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> packet{};
        const auto length = make_discovery_packet(
            mesh::protocol::PacketType::ContactAccept,
            4, 1, kHashB, kHashA,
            discovery_public_key_b(), kHashB, 0x41, "mesh-client-z", packet);
        assert(state.submit_discovery_accept(kTokenB, packet.data(), length, 0) ==
               mesh::local_api::DiscoverySubmitResult::InvalidPacket);
        state.enable_discovery(0);
        assert(state.submit_discovery_accept(kTokenB, packet.data(), length, 0) ==
               mesh::local_api::DiscoverySubmitResult::Accepted);
        mesh::local_api::MessageId message_id{};
        std::copy(packet.begin() + 10, packet.begin() + 26, message_id.begin());
        std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> due{};
        std::size_t due_length = 0;
        assert(state.next_discovery_outbound(0, due.data(), due.size(), due_length));
        assert(state.record_discovery_attempt(
            mesh::protocol::PacketType::ContactAccept, message_id, 0, true, 0));
        assert(!state.next_discovery_outbound(0, due.data(), due.size(), due_length));
        assert(state.next_discovery_outbound(600, due.data(), due.size(), due_length));
        assert(state.record_discovery_attempt(
            mesh::protocol::PacketType::ContactAccept, message_id, 600, true, 0));
        assert(!state.next_discovery_outbound(
            1200, due.data(), due.size(), due_length));
    }
}
