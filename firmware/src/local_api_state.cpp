#include "mesh/local_api_state.hpp"

#include <algorithm>
#include <cstring>

#include "mesh/sha256.hpp"

namespace mesh::local_api {
namespace {

constexpr std::array<std::uint8_t, 4> kSnapshotMagic{'M', 'S', 'H', '3'};
constexpr std::uint8_t kSnapshotVersion1 = 1;
constexpr std::uint8_t kSnapshotVersion = 2;

bool same_token(const SessionToken& left, const SessionToken& right) {
    std::uint8_t difference = 0;
    for (std::size_t index = 0; index < left.bytes.size(); ++index) {
        difference |= static_cast<std::uint8_t>(left.bytes[index] ^ right.bytes[index]);
    }
    return difference == 0;
}

bool empty_token(const SessionToken& token) {
    std::uint8_t combined = 0;
    for (const auto byte : token.bytes) {
        combined |= byte;
    }
    return combined == 0;
}

bool decode_complete_packet(
    const std::uint8_t* packet,
    std::size_t length,
    protocol::Header& header) {
    if (packet == nullptr || length < protocol::kHeaderSize ||
        length > protocol::kMaxPacketSize) {
        return false;
    }
    std::uint16_t payload_length = 0;
    return protocol::decode_header(packet, length, header, payload_length) &&
           protocol::kHeaderSize + payload_length == length;
}

bool valid_direct_payload(const protocol::Header& header) {
    return (header.type == protocol::PacketType::Data ||
            header.type == protocol::PacketType::DeliveryAcknowledgement) &&
           header.flags == 0 && header.ttl == 1 && header.source_node != 0 &&
           header.destination_node != 0 &&
           header.next_hop_node == header.destination_node;
}

// Discovery payload layout (all multi-byte integers are implicit byte arrays):
//   version(1) | label_length(1) | label | public_key(32) | user_hash(8) | nonce(16)
constexpr std::uint8_t kDiscoveryPayloadVersion = 1;
constexpr std::size_t kDiscoveryPayloadFixedSize = 2 + 32 + 8 + 16;

struct ParsedDiscovery {
    protocol::Header header{};
    UserHash user_hash{};
    std::array<std::uint8_t, 32> public_key{};
    std::array<std::uint8_t, 16> nonce{};
    std::array<char, kDiscoveryMaxLabelBytes + 1> label{};
};

bool all_zero(const std::uint8_t* data, std::size_t length) {
    std::uint8_t combined = 0;
    for (std::size_t index = 0; index < length; ++index) {
        combined |= data[index];
    }
    return combined == 0;
}

bool parse_discovery_packet(
    const std::uint8_t* packet,
    std::size_t length,
    ParsedDiscovery& parsed) {
    protocol::Header header{};
    if (!decode_complete_packet(packet, length, header) ||
        (header.type != protocol::PacketType::ContactAnnounce &&
         header.type != protocol::PacketType::ContactAccept) ||
        header.flags != 0 || header.ttl != 1 || header.source_node == 0 ||
        header.source_node == protocol::kBroadcastNodeId ||
        all_zero(header.message_id.data(), header.message_id.size())) {
        return false;
    }
    const std::size_t payload_length = length - protocol::kHeaderSize;
    if (payload_length < kDiscoveryPayloadFixedSize) {
        return false;
    }
    const std::uint8_t* payload = packet + protocol::kHeaderSize;
    if (payload[0] != kDiscoveryPayloadVersion) {
        return false;
    }
    const std::size_t label_length = payload[1];
    if (label_length > kDiscoveryMaxLabelBytes ||
        payload_length != kDiscoveryPayloadFixedSize + label_length) {
        return false;
    }
    for (std::size_t index = 0; index < label_length; ++index) {
        const std::uint8_t byte = payload[2 + index];
        // Printable ASCII without JSON-significant characters; the label is a
        // display hint only and is emitted verbatim into JSON responses.
        if (byte < 0x20U || byte > 0x7eU || byte == '"' || byte == '\\') {
            return false;
        }
        parsed.label[index] = static_cast<char>(byte);
    }
    const std::uint8_t* public_key = payload + 2 + label_length;
    const std::uint8_t* user_hash = public_key + 32;
    const std::uint8_t* nonce = user_hash + 8;
    std::array<std::uint8_t, 32> digest{};
    crypto::sha256(public_key, 32, digest);
    if (!std::equal(digest.begin(), digest.begin() + 8, user_hash) ||
        !std::equal(digest.begin(), digest.begin() + 8, header.sender_hash.begin()) ||
        all_zero(nonce, 16)) {
        return false;
    }
    if (header.type == protocol::PacketType::ContactAnnounce) {
        if (header.destination_node != protocol::kBroadcastNodeId ||
            header.next_hop_node != protocol::kBroadcastNodeId ||
            !all_zero(header.recipient_hash.data(), header.recipient_hash.size())) {
            return false;
        }
    } else if (header.destination_node == 0 ||
               header.destination_node == protocol::kBroadcastNodeId ||
               header.next_hop_node != header.destination_node ||
               all_zero(header.recipient_hash.data(), header.recipient_hash.size())) {
        return false;
    }
    parsed.header = header;
    std::copy(user_hash, user_hash + 8, parsed.user_hash.begin());
    std::copy(public_key, public_key + 32, parsed.public_key.begin());
    std::copy(nonce, nonce + 16, parsed.nonce.begin());
    return true;
}

void put_u16(std::uint8_t* output, std::uint16_t value) {
    output[0] = static_cast<std::uint8_t>(value >> 8U);
    output[1] = static_cast<std::uint8_t>(value);
}

std::uint16_t read_u16(const std::uint8_t* input) {
    return static_cast<std::uint16_t>(
        (static_cast<std::uint16_t>(input[0]) << 8U) | input[1]);
}

void put_u32(std::uint8_t* output, std::uint32_t value) {
    output[0] = static_cast<std::uint8_t>(value >> 24U);
    output[1] = static_cast<std::uint8_t>(value >> 16U);
    output[2] = static_cast<std::uint8_t>(value >> 8U);
    output[3] = static_cast<std::uint8_t>(value);
}

std::uint32_t read_u32(const std::uint8_t* input) {
    return (static_cast<std::uint32_t>(input[0]) << 24U) |
           (static_cast<std::uint32_t>(input[1]) << 16U) |
           (static_cast<std::uint32_t>(input[2]) << 8U) |
           static_cast<std::uint32_t>(input[3]);
}

std::uint32_t crc32(const std::uint8_t* data, std::size_t length) {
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

bool time_reached(std::uint32_t now, std::uint32_t deadline) {
    return static_cast<std::int32_t>(now - deadline) >= 0;
}

std::uint32_t retry_delay(std::uint8_t attempts) {
    if (attempts >= kFastRetryAttempts) {
        return kSlowRetryDelayMs;
    }
    std::uint32_t delay = kInitialRetryDelayMs;
    for (std::uint8_t index = 1; index < attempts && delay < kMaximumRetryDelayMs;
         ++index) {
        delay = std::min(delay * 2U, kMaximumRetryDelayMs);
    }
    return delay;
}

bool same_packet_key(
    const protocol::Header& left,
    const protocol::Header& right) {
    return left.type == right.type && left.source_node == right.source_node &&
           left.message_id == right.message_id &&
           left.recipient_hash == right.recipient_hash;
}

}  // namespace

LocalApiState::LocalApiState(
    std::uint16_t local_node_id,
    StatePersistence* persistence)
    : local_node_id_(local_node_id), persistence_(persistence) {}

bool LocalApiState::begin() {
    if (persistence_ == nullptr) {
        return true;
    }
    std::size_t length = 0;
    const auto result = persistence_->load(
        snapshot_buffer_.data(), snapshot_buffer_.size(), length);
    if (result == LoadResult::NotFound) {
        return true;
    }
    return result == LoadResult::Loaded &&
           decode_snapshot(snapshot_buffer_.data(), length);
}

bool LocalApiState::register_client(
    const UserHash& user_hash,
    const SessionToken& token) {
    if (empty_token(token)) {
        return false;
    }
    for (auto& client : clients_) {
        if (client.active && client.user_hash == user_hash) {
            client.token = token;
            return true;
        }
    }
    for (auto& client : clients_) {
        if (!client.active) {
            client = {true, user_hash, token};
            return true;
        }
    }
    return false;
}

bool LocalApiState::authorized(const SessionToken& token) const {
    return find_client(token) != nullptr;
}

SubmitResult LocalApiState::submit(
    const SessionToken& token,
    const std::uint8_t* packet,
    std::size_t length) {
    const auto* client = find_client(token);
    if (client == nullptr) {
        return SubmitResult::Unauthorized;
    }
    protocol::Header header{};
    if (!decode_complete_packet(packet, length, header) ||
        !valid_direct_payload(header) || header.source_node != local_node_id_ ||
        header.destination_node == local_node_id_ ||
        header.sender_hash != client->user_hash) {
        return SubmitResult::InvalidPacket;
    }
    for (std::size_t index = 0; index < outbound_count_; ++index) {
        protocol::Header existing{};
        if (decode_complete_packet(
                outbound_[index].bytes.data(), outbound_[index].length, existing) &&
            same_packet_key(existing, header)) {
            return SubmitResult::Accepted;
        }
    }
    if (outbound_count_ == outbound_.size()) {
        return SubmitResult::QueueFull;
    }

    auto& queued = outbound_[outbound_count_++];
    std::copy(packet, packet + length, queued.bytes.begin());
    queued.length = length;
    queued.state = TransportState::Queued;
    queued.attempts = 0;
    queued.next_attempt_ms = 0;
    if (!persist()) {
        queued = {};
        --outbound_count_;
        return SubmitResult::StorageError;
    }
    return SubmitResult::Accepted;
}

InboxResult LocalApiState::accept_inbound(
    const std::uint8_t* packet,
    std::size_t length) {
    protocol::Header header{};
    if (!decode_complete_packet(packet, length, header) ||
        !valid_direct_payload(header) || header.source_node == local_node_id_) {
        return InboxResult::InvalidPacket;
    }
    if (header.destination_node != local_node_id_) {
        return InboxResult::NotForNode;
    }

    std::size_t user_count = 0;
    for (std::size_t index = 0; index < inbox_count_; ++index) {
        protocol::Header existing{};
        if (!decode_complete_packet(
                inbox_[index].bytes.data(), inbox_[index].length, existing)) {
            return InboxResult::StorageError;
        }
        if (same_packet_key(existing, header)) {
            return InboxResult::Duplicate;
        }
        if (existing.recipient_hash == header.recipient_hash) {
            ++user_count;
        }
    }
    if (inbox_count_ == inbox_.size() || user_count == kPerUserInboxCapacity) {
        return InboxResult::QueueFull;
    }

    auto& queued = inbox_[inbox_count_++];
    std::copy(packet, packet + length, queued.bytes.begin());
    queued.length = length;
    if (!persist()) {
        queued = {};
        --inbox_count_;
        return InboxResult::StorageError;
    }
    return InboxResult::Accepted;
}

CustodyResult LocalApiState::accept_custody_ack(
    const std::uint8_t* packet,
    std::size_t length) {
    protocol::Header ack{};
    std::uint16_t payload_length = 0;
    if (packet == nullptr || length != protocol::kHeaderSize ||
        !protocol::decode_header(packet, length, ack, payload_length) ||
        payload_length != 0 ||
        ack.type != protocol::PacketType::CustodyAcknowledgement ||
        ack.flags != 0 || ack.ttl != 1 ||
        ack.destination_node != local_node_id_ ||
        ack.next_hop_node != local_node_id_ || ack.source_node == local_node_id_) {
        return CustodyResult::InvalidPacket;
    }

    for (std::size_t index = 0; index < outbound_count_; ++index) {
        protocol::Header original{};
        if (!decode_complete_packet(
                outbound_[index].bytes.data(), outbound_[index].length, original)) {
            return CustodyResult::StorageError;
        }
        if (original.message_id != ack.message_id ||
            original.source_node != ack.destination_node ||
            original.destination_node != ack.source_node ||
            original.sender_hash != ack.recipient_hash ||
            original.recipient_hash != ack.sender_hash) {
            continue;
        }
        if (original.type == protocol::PacketType::DeliveryAcknowledgement) {
            return remove_outbound(index) ? CustodyResult::Accepted
                                          : CustodyResult::StorageError;
        }
        if (original.type != protocol::PacketType::Data) {
            return CustodyResult::InvalidPacket;
        }
        const auto previous = outbound_[index].state;
        outbound_[index].state = TransportState::WaitingAcknowledgement;
        if (!persist()) {
            outbound_[index].state = previous;
            return CustodyResult::StorageError;
        }
        return CustodyResult::Accepted;
    }
    return CustodyResult::NotMatched;
}

bool LocalApiState::next_outbound(
    std::uint32_t now_ms,
    std::uint8_t* packet,
    std::size_t capacity,
    std::size_t& length) const {
    if (packet == nullptr) {
        return false;
    }
    for (std::size_t index = 0; index < outbound_count_; ++index) {
        const auto& queued = outbound_[index];
        if ((queued.state != TransportState::Queued &&
             queued.state != TransportState::Transmitting) ||
            !time_reached(now_ms, queued.next_attempt_ms) ||
            capacity < queued.length) {
            continue;
        }
        std::copy(
            queued.bytes.begin(), queued.bytes.begin() + queued.length, packet);
        length = queued.length;
        return true;
    }
    return false;
}

bool LocalApiState::record_outbound_attempt(
    protocol::PacketType type,
    const MessageId& message_id,
    std::uint32_t now_ms,
    bool /*transmitted*/,
    std::uint32_t jitter_ms) {
    for (std::size_t index = 0; index < outbound_count_; ++index) {
        protocol::Header header{};
        if (!decode_complete_packet(
                outbound_[index].bytes.data(), outbound_[index].length, header) ||
            header.type != type || header.message_id != message_id) {
            continue;
        }
        const auto previous = outbound_[index];
        auto active_retry_ms = outbound_[index].active_retry_ms;
        if (outbound_[index].attempts != 0) {
            const auto elapsed_ms = now_ms - outbound_[index].last_attempt_ms;
            active_retry_ms = elapsed_ms >= kOutboundRetentionMs - active_retry_ms
                                  ? kOutboundRetentionMs
                                  : active_retry_ms + elapsed_ms;
        }

        if (active_retry_ms >= kOutboundRetentionMs &&
            header.type == protocol::PacketType::Data) {
            // DATA retains a terminal record until its sender persists the
            // state. DELIVERY_ACK keeps retrying because it is the only final
            // delivery proof available to the sender.
            outbound_[index].active_retry_ms = active_retry_ms;
            outbound_[index].last_attempt_ms = now_ms;
            outbound_[index].state = TransportState::Expired;
        } else {
            outbound_[index].active_retry_ms = active_retry_ms;
            outbound_[index].last_attempt_ms = now_ms;
            if (outbound_[index].attempts < kFastRetryAttempts) {
                ++outbound_[index].attempts;
            }
            outbound_[index].state = TransportState::Transmitting;
            outbound_[index].next_attempt_ms =
                now_ms + retry_delay(outbound_[index].attempts) +
                std::min(jitter_ms, kMaximumRetryDelayMs);
        }
        if (!persist()) {
            outbound_[index] = previous;
            return false;
        }
        return true;
    }
    return false;
}

void LocalApiState::expire_discovery(std::uint32_t now_ms) {
    if (discovery_enabled_ && time_reached(now_ms, discovery_until_ms_)) {
        discovery_enabled_ = false;
        for (auto& entry : discovery_) {
            entry = {};
        }
        discovery_outbound_count_ = 0;
        for (auto& outbound : discovery_outbound_) {
            outbound = {};
        }
        return;
    }
    for (auto& entry : discovery_) {
        if (entry.active && now_ms - entry.received_ms >= kDiscoveryWindowMs) {
            entry = {};
        }
    }
}

void LocalApiState::enable_discovery(std::uint32_t now_ms) {
    discovery_enabled_ = true;
    discovery_until_ms_ = now_ms + kDiscoveryWindowMs;
    for (auto& entry : discovery_) {
        entry = {};
    }
    discovery_outbound_count_ = 0;
    for (auto& outbound : discovery_outbound_) {
        outbound = {};
    }
}

void LocalApiState::disable_discovery() {
    discovery_enabled_ = false;
    discovery_until_ms_ = 0;
    for (auto& entry : discovery_) {
        entry = {};
    }
    discovery_outbound_count_ = 0;
    for (auto& outbound : discovery_outbound_) {
        outbound = {};
    }
}

bool LocalApiState::discovery_active(std::uint32_t now_ms) {
    expire_discovery(now_ms);
    return discovery_enabled_;
}

bool LocalApiState::queue_discovery_outbound(
    const std::uint8_t* packet,
    std::size_t length,
    protocol::PacketType type,
    const MessageId& message_id,
    std::uint8_t repeats,
    std::uint32_t now_ms) {
    for (std::size_t index = 0; index < discovery_outbound_count_; ++index) {
        if (discovery_outbound_[index].type == type &&
            discovery_outbound_[index].message_id == message_id) {
            return true;
        }
    }
    if (discovery_outbound_count_ == discovery_outbound_.size()) {
        return false;
    }
    auto& queued = discovery_outbound_[discovery_outbound_count_++];
    std::copy(packet, packet + length, queued.bytes.begin());
    queued.length = length;
    queued.type = type;
    queued.message_id = message_id;
    queued.remaining = repeats;
    queued.next_attempt_ms = now_ms;
    return true;
}

bool LocalApiState::remove_discovery_outbound(std::size_t index) {
    std::move(
        discovery_outbound_.begin() + static_cast<std::ptrdiff_t>(index) + 1,
        discovery_outbound_.begin() +
            static_cast<std::ptrdiff_t>(discovery_outbound_count_),
        discovery_outbound_.begin() + static_cast<std::ptrdiff_t>(index));
    --discovery_outbound_count_;
    discovery_outbound_[discovery_outbound_count_] = {};
    return true;
}

DiscoverySubmitResult LocalApiState::submit_discovery_announce(
    const SessionToken& token,
    const std::uint8_t* packet,
    std::size_t length,
    std::uint32_t now_ms) {
    const auto* client = find_client(token);
    if (client == nullptr) {
        return DiscoverySubmitResult::Unauthorized;
    }
    ParsedDiscovery parsed{};
    if (!parse_discovery_packet(packet, length, parsed) ||
        parsed.header.type != protocol::PacketType::ContactAnnounce ||
        parsed.header.source_node != local_node_id_ ||
        parsed.header.sender_hash != client->user_hash) {
        return DiscoverySubmitResult::InvalidPacket;
    }
    if (!discovery_active(now_ms)) {
        discovery_enabled_ = true;
        discovery_until_ms_ = now_ms + kDiscoveryWindowMs;
    }
    return queue_discovery_outbound(
               packet, length, parsed.header.type, parsed.header.message_id,
               kDiscoveryAnnounceRepeats, now_ms)
               ? DiscoverySubmitResult::Accepted
               : DiscoverySubmitResult::QueueFull;
}

DiscoverySubmitResult LocalApiState::submit_discovery_accept(
    const SessionToken& token,
    const std::uint8_t* packet,
    std::size_t length,
    std::uint32_t now_ms) {
    const auto* client = find_client(token);
    if (client == nullptr) {
        return DiscoverySubmitResult::Unauthorized;
    }
    ParsedDiscovery parsed{};
    if (!parse_discovery_packet(packet, length, parsed) ||
        parsed.header.type != protocol::PacketType::ContactAccept ||
        parsed.header.source_node != local_node_id_ ||
        parsed.header.destination_node == local_node_id_ ||
        parsed.header.sender_hash != client->user_hash ||
        !discovery_active(now_ms)) {
        return DiscoverySubmitResult::InvalidPacket;
    }
    return queue_discovery_outbound(
               packet, length, parsed.header.type, parsed.header.message_id,
               kDiscoveryAcceptRepeats, now_ms)
               ? DiscoverySubmitResult::Accepted
               : DiscoverySubmitResult::QueueFull;
}

DiscoveryAcceptResult LocalApiState::accept_discovery(
    const std::uint8_t* packet,
    std::size_t length,
    std::uint32_t now_ms,
    std::int16_t rssi_dbm_x10) {
    ParsedDiscovery parsed{};
    if (!parse_discovery_packet(packet, length, parsed) ||
        parsed.header.source_node == local_node_id_) {
        return DiscoveryAcceptResult::InvalidPacket;
    }
    expire_discovery(now_ms);
    if (!discovery_enabled_) {
        return DiscoveryAcceptResult::NotListening;
    }
    if (parsed.header.type == protocol::PacketType::ContactAccept) {
        if (parsed.header.destination_node != local_node_id_) {
            return DiscoveryAcceptResult::InvalidPacket;
        }
        bool recipient_registered = false;
        for (const auto& client : clients_) {
            if (client.active && client.user_hash == parsed.header.recipient_hash) {
                recipient_registered = true;
            }
        }
        if (!recipient_registered) {
            return DiscoveryAcceptResult::InvalidPacket;
        }
    }
    for (auto& entry : discovery_) {
        if (entry.active && entry.type == parsed.header.type &&
            entry.source_node == parsed.header.source_node &&
            entry.user_hash == parsed.user_hash && entry.nonce == parsed.nonce) {
            entry.received_ms = now_ms;
            entry.rssi_dbm_x10 = rssi_dbm_x10;
            return DiscoveryAcceptResult::Duplicate;
        }
    }
    for (auto& entry : discovery_) {
        if (!entry.active) {
            entry.active = true;
            entry.type = parsed.header.type;
            entry.source_node = parsed.header.source_node;
            entry.recipient_hash = parsed.header.recipient_hash;
            entry.user_hash = parsed.user_hash;
            entry.public_key = parsed.public_key;
            entry.nonce = parsed.nonce;
            entry.label = parsed.label;
            entry.rssi_dbm_x10 = rssi_dbm_x10;
            entry.received_ms = now_ms;
            return DiscoveryAcceptResult::Accepted;
        }
    }
    return DiscoveryAcceptResult::QueueFull;
}

bool LocalApiState::next_discovery_outbound(
    std::uint32_t now_ms,
    std::uint8_t* packet,
    std::size_t capacity,
    std::size_t& length) {
    if (packet == nullptr) {
        return false;
    }
    expire_discovery(now_ms);
    for (std::size_t index = 0; index < discovery_outbound_count_; ++index) {
        const auto& queued = discovery_outbound_[index];
        if (!time_reached(now_ms, queued.next_attempt_ms) ||
            capacity < queued.length) {
            continue;
        }
        std::copy(queued.bytes.begin(), queued.bytes.begin() + queued.length, packet);
        length = queued.length;
        return true;
    }
    return false;
}

bool LocalApiState::record_discovery_attempt(
    protocol::PacketType type,
    const MessageId& message_id,
    std::uint32_t now_ms,
    bool transmitted,
    std::uint32_t jitter_ms) {
    for (std::size_t index = 0; index < discovery_outbound_count_; ++index) {
        if (discovery_outbound_[index].type != type ||
            discovery_outbound_[index].message_id != message_id) {
            continue;
        }
        const auto next_ms = now_ms + 600U + std::min(jitter_ms, 5000U);
        if (transmitted && discovery_outbound_[index].remaining <= 1) {
            remove_discovery_outbound(index);
        } else {
            if (transmitted) {
                --discovery_outbound_[index].remaining;
            }
            discovery_outbound_[index].next_attempt_ms = next_ms;
        }
        return true;
    }
    return false;
}

std::size_t LocalApiState::discovery_peers(
    const SessionToken& token,
    std::uint32_t now_ms,
    DiscoveryPeer* peers,
    std::size_t capacity) {
    const auto* client = find_client(token);
    if (client == nullptr || peers == nullptr) {
        return 0;
    }
    expire_discovery(now_ms);
    std::size_t count = 0;
    for (const auto& entry : discovery_) {
        if (!entry.active || count >= capacity ||
            (entry.type == protocol::PacketType::ContactAccept &&
             entry.recipient_hash != client->user_hash)) {
            continue;
        }
        auto& peer = peers[count++];
        peer.type = entry.type;
        peer.source_node = entry.source_node;
        peer.user_hash = entry.user_hash;
        peer.public_key = entry.public_key;
        peer.nonce = entry.nonce;
        peer.label = entry.label;
        peer.rssi_dbm_x10 = entry.rssi_dbm_x10;
    }
    return count;
}

bool LocalApiState::read_inbound(
    const SessionToken& token,
    std::size_t match_index,
    std::uint8_t* packet,
    std::size_t capacity,
    std::size_t& length) const {
    const auto* client = find_client(token);
    if (client == nullptr || packet == nullptr) {
        return false;
    }
    std::size_t matched = 0;
    for (std::size_t index = 0; index < inbox_count_; ++index) {
        protocol::Header header{};
        if (!decode_complete_packet(
                inbox_[index].bytes.data(), inbox_[index].length, header) ||
            header.recipient_hash != client->user_hash) {
            continue;
        }
        if (matched++ != match_index) {
            continue;
        }
        if (capacity < inbox_[index].length) {
            return false;
        }
        std::copy(
            inbox_[index].bytes.begin(),
            inbox_[index].bytes.begin() + inbox_[index].length,
            packet);
        length = inbox_[index].length;
        return true;
    }
    return false;
}

RemoveResult LocalApiState::acknowledge_inbound(
    const SessionToken& token,
    protocol::PacketType type,
    std::uint16_t source_node,
    const MessageId& message_id) {
    const auto* client = find_client(token);
    if (client == nullptr) {
        return RemoveResult::Unauthorized;
    }
    for (std::size_t index = 0; index < inbox_count_; ++index) {
        protocol::Header header{};
        if (!decode_complete_packet(
                inbox_[index].bytes.data(), inbox_[index].length, header)) {
            return RemoveResult::StorageError;
        }
        if (header.type == type && header.source_node == source_node &&
            header.message_id == message_id &&
            header.recipient_hash == client->user_hash) {
            return remove_inbound(index) ? RemoveResult::Removed
                                         : RemoveResult::StorageError;
        }
    }
    return RemoveResult::NotFound;
}

RemoveResult LocalApiState::confirm_delivery(
    const SessionToken& token,
    const MessageId& message_id) {
    const auto* client = find_client(token);
    if (client == nullptr) {
        return RemoveResult::Unauthorized;
    }
    for (std::size_t index = 0; index < outbound_count_; ++index) {
        protocol::Header header{};
        if (!decode_complete_packet(
                outbound_[index].bytes.data(), outbound_[index].length, header)) {
            return RemoveResult::StorageError;
        }
        if (header.type == protocol::PacketType::Data &&
            header.message_id == message_id &&
            header.sender_hash == client->user_hash &&
            outbound_[index].state == TransportState::WaitingAcknowledgement) {
            return remove_outbound(index) ? RemoveResult::Removed
                                          : RemoveResult::StorageError;
        }
    }
    return RemoveResult::NotFound;
}

RemoveResult LocalApiState::acknowledge_outbox(
    const SessionToken& token,
    const MessageId& message_id) {
    const auto* client = find_client(token);
    if (client == nullptr) {
        return RemoveResult::Unauthorized;
    }
    for (std::size_t index = 0; index < outbound_count_; ++index) {
        protocol::Header header{};
        if (!decode_complete_packet(
                outbound_[index].bytes.data(), outbound_[index].length, header)) {
            return RemoveResult::StorageError;
        }
        if (header.type == protocol::PacketType::Data &&
            header.message_id == message_id &&
            header.sender_hash == client->user_hash &&
            outbound_[index].state == TransportState::Expired) {
            return remove_outbound(index) ? RemoveResult::Removed
                                          : RemoveResult::StorageError;
        }
    }
    return RemoveResult::NotFound;
}

std::size_t LocalApiState::outbox_statuses(
    const SessionToken& token,
    OutboxStatus* statuses,
    std::size_t capacity) const {
    const auto* client = find_client(token);
    if (client == nullptr || statuses == nullptr) {
        return 0;
    }
    std::size_t count = 0;
    for (std::size_t index = 0; index < outbound_count_ && count < capacity;
         ++index) {
        protocol::Header header{};
        if (decode_complete_packet(
                outbound_[index].bytes.data(), outbound_[index].length, header) &&
            header.sender_hash == client->user_hash &&
            header.type == protocol::PacketType::Data) {
            statuses[count++] = {header.message_id, outbound_[index].state};
        }
    }
    return count;
}

std::size_t LocalApiState::registered_count() const {
    return static_cast<std::size_t>(std::count_if(
        clients_.begin(), clients_.end(), [](const RegisteredClient& client) {
            return client.active;
        }));
}

std::size_t LocalApiState::queued_count() const {
    return outbound_count_;
}

std::size_t LocalApiState::inbox_count() const {
    return inbox_count_;
}

const LocalApiState::RegisteredClient* LocalApiState::find_client(
    const SessionToken& token) const {
    if (empty_token(token)) {
        return nullptr;
    }
    for (const auto& client : clients_) {
        if (client.active && same_token(client.token, token)) {
            return &client;
        }
    }
    return nullptr;
}

bool LocalApiState::persist() {
    if (persistence_ == nullptr) {
        return true;
    }
    std::size_t length = 0;
    return encode_snapshot(length) &&
           persistence_->save(snapshot_buffer_.data(), length);
}

bool LocalApiState::encode_snapshot(std::size_t& length) {
    std::size_t offset = 0;
    std::copy(kSnapshotMagic.begin(), kSnapshotMagic.end(), snapshot_buffer_.begin());
    offset += kSnapshotMagic.size();
    snapshot_buffer_[offset++] = kSnapshotVersion;
    snapshot_buffer_[offset++] = static_cast<std::uint8_t>(outbound_count_);
    snapshot_buffer_[offset++] = static_cast<std::uint8_t>(inbox_count_);
    snapshot_buffer_[offset++] = 0;

    for (std::size_t index = 0; index < outbound_count_; ++index) {
        const auto& queued = outbound_[index];
        if (queued.length > protocol::kMaxPacketSize ||
            offset + 8 + queued.length + 4 > snapshot_buffer_.size()) {
            return false;
        }
        snapshot_buffer_[offset++] = static_cast<std::uint8_t>(queued.state);
        snapshot_buffer_[offset++] = queued.attempts;
        put_u16(snapshot_buffer_.data() + offset, static_cast<std::uint16_t>(queued.length));
        offset += 2;
        put_u32(snapshot_buffer_.data() + offset, queued.active_retry_ms);
        offset += 4;
        std::copy(queued.bytes.begin(), queued.bytes.begin() + queued.length,
                  snapshot_buffer_.begin() + offset);
        offset += queued.length;
    }
    for (std::size_t index = 0; index < inbox_count_; ++index) {
        const auto& queued = inbox_[index];
        if (queued.length > protocol::kMaxPacketSize || offset + 2 + queued.length + 4 > snapshot_buffer_.size()) {
            return false;
        }
        put_u16(snapshot_buffer_.data() + offset, static_cast<std::uint16_t>(queued.length));
        offset += 2;
        std::copy(queued.bytes.begin(), queued.bytes.begin() + queued.length,
                  snapshot_buffer_.begin() + offset);
        offset += queued.length;
    }
    put_u32(snapshot_buffer_.data() + offset, crc32(snapshot_buffer_.data(), offset));
    length = offset + 4;
    return true;
}

bool LocalApiState::decode_snapshot(const std::uint8_t* encoded, std::size_t length) {
    if (encoded == nullptr || length < 12 ||
        !std::equal(kSnapshotMagic.begin(), kSnapshotMagic.end(), encoded) ||
        (encoded[4] != kSnapshotVersion1 && encoded[4] != kSnapshotVersion) ||
        read_u32(encoded + length - 4) != crc32(encoded, length - 4)) {
        return false;
    }
    const auto snapshot_version = encoded[4];
    const auto outbound_count = static_cast<std::size_t>(encoded[5]);
    const auto inbox_count = static_cast<std::size_t>(encoded[6]);
    if (outbound_count > outbound_.size() || inbox_count > inbox_.size()) {
        return false;
    }

    std::array<QueuedPacket, kPersistentOutboundCapacity> outbound{};
    std::array<InboxPacket, kPersistentInboundCapacity> inbox{};
    std::size_t offset = 8;
    for (std::size_t index = 0; index < outbound_count; ++index) {
        const auto metadata_length =
            snapshot_version == kSnapshotVersion ? 8U : 4U;
        if (offset + metadata_length > length - 4) {
            return false;
        }
        const auto state = static_cast<TransportState>(encoded[offset++]);
        const auto attempts = encoded[offset++];
        const auto packet_length = static_cast<std::size_t>(read_u16(encoded + offset));
        offset += 2;
        std::uint32_t active_retry_ms = 0;
        if (snapshot_version == kSnapshotVersion) {
            active_retry_ms = read_u32(encoded + offset);
            offset += 4;
        }
        if (state < TransportState::Queued || state > TransportState::Expired ||
            attempts > kFastRetryAttempts ||
            active_retry_ms > kOutboundRetentionMs ||
            packet_length < protocol::kHeaderSize || packet_length > protocol::kMaxPacketSize ||
            offset + packet_length > length - 4) {
            return false;
        }
        protocol::Header header{};
        if (!decode_complete_packet(encoded + offset, packet_length, header) ||
            !valid_direct_payload(header) || header.source_node != local_node_id_) {
            return false;
        }
        std::copy(encoded + offset, encoded + offset + packet_length,
                  outbound[index].bytes.begin());
        outbound[index].length = packet_length;
        outbound[index].state = state;
        outbound[index].attempts = attempts;
        outbound[index].next_attempt_ms = 0;
        outbound[index].active_retry_ms = active_retry_ms;
        outbound[index].last_attempt_ms = 0;
        offset += packet_length;
    }
    for (std::size_t index = 0; index < inbox_count; ++index) {
        if (offset + 2 > length - 4) {
            return false;
        }
        const auto packet_length = static_cast<std::size_t>(read_u16(encoded + offset));
        offset += 2;
        if (packet_length < protocol::kHeaderSize || packet_length > protocol::kMaxPacketSize ||
            offset + packet_length > length - 4) {
            return false;
        }
        protocol::Header header{};
        if (!decode_complete_packet(encoded + offset, packet_length, header) ||
            !valid_direct_payload(header) || header.destination_node != local_node_id_) {
            return false;
        }
        std::copy(encoded + offset, encoded + offset + packet_length,
                  inbox[index].bytes.begin());
        inbox[index].length = packet_length;
        offset += packet_length;
    }
    if (offset != length - 4) {
        return false;
    }
    outbound_ = outbound;
    outbound_count_ = outbound_count;
    inbox_ = inbox;
    inbox_count_ = inbox_count;
    return true;
}

bool LocalApiState::remove_outbound(std::size_t index) {
    const auto removed = outbound_[index];
    std::move(outbound_.begin() + index + 1, outbound_.begin() + outbound_count_,
              outbound_.begin() + index);
    --outbound_count_;
    outbound_[outbound_count_] = {};
    if (persist()) {
        return true;
    }
    std::move_backward(outbound_.begin() + index, outbound_.begin() + outbound_count_,
                       outbound_.begin() + outbound_count_ + 1);
    outbound_[index] = removed;
    ++outbound_count_;
    return false;
}

bool LocalApiState::remove_inbound(std::size_t index) {
    const auto removed = inbox_[index];
    std::move(inbox_.begin() + index + 1, inbox_.begin() + inbox_count_,
              inbox_.begin() + index);
    --inbox_count_;
    inbox_[inbox_count_] = {};
    if (persist()) {
        return true;
    }
    std::move_backward(inbox_.begin() + index, inbox_.begin() + inbox_count_,
                       inbox_.begin() + inbox_count_ + 1);
    inbox_[index] = removed;
    ++inbox_count_;
    return false;
}

}  // namespace mesh::local_api
