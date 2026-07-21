#include "mesh/local_api_state.hpp"

#include <algorithm>

namespace mesh::local_api {
namespace {

bool same_token(const SessionToken& left, const SessionToken& right) {
    // Compare every byte so an early mismatch does not short-circuit authentication.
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

bool valid_direct_packet(const protocol::Header& header) {
    return header.type == protocol::PacketType::Data && header.flags == 0 &&
           header.ttl == 1 && header.source_node != 0 &&
           header.destination_node != 0 &&
           header.next_hop_node == header.destination_node;
}

}  // namespace

LocalApiState::LocalApiState(std::uint16_t local_node_id)
    : local_node_id_(local_node_id) {}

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
        !valid_direct_packet(header) ||
        header.source_node != local_node_id_ ||
        header.destination_node == local_node_id_ ||
        header.sender_hash != client->user_hash) {
        return SubmitResult::InvalidPacket;
    }
    if (outbound_count_ == outbound_.size()) {
        return SubmitResult::QueueFull;
    }

    // Phase 1 acceptance is RAM-only; durable custody belongs to the mailbox phase.
    auto& queued = outbound_[outbound_tail_];
    std::copy(packet, packet + length, queued.bytes.begin());
    queued.length = length;
    outbound_tail_ = (outbound_tail_ + 1) % outbound_.size();
    ++outbound_count_;
    return SubmitResult::Accepted;
}

InboxResult LocalApiState::accept_inbound(
    const std::uint8_t* packet,
    std::size_t length) {
    protocol::Header header{};
    if (!decode_complete_packet(packet, length, header) ||
        !valid_direct_packet(header) || header.source_node == local_node_id_) {
        return InboxResult::InvalidPacket;
    }
    if (header.destination_node != local_node_id_) {
        return InboxResult::NotForNode;
    }
    if (inbox_count_ == inbox_.size()) {
        return InboxResult::QueueFull;
    }

    // Phase 2 inbox custody lasts only until pull or reset. LittleFS belongs to Phase 3.
    auto& queued = inbox_[inbox_count_++];
    std::copy(packet, packet + length, queued.bytes.begin());
    queued.length = length;
    queued.recipient_hash = header.recipient_hash;
    return InboxResult::Accepted;
}

bool LocalApiState::pop_inbound(
    const SessionToken& token,
    std::uint8_t* packet,
    std::size_t capacity,
    std::size_t& length) {
    const auto* client = find_client(token);
    if (client == nullptr || packet == nullptr) {
        return false;
    }

    for (std::size_t index = 0; index < inbox_count_; ++index) {
        const auto& queued = inbox_[index];
        if (queued.recipient_hash != client->user_hash) {
            continue;
        }
        if (capacity < queued.length) {
            return false;
        }

        std::copy(
            queued.bytes.begin(), queued.bytes.begin() + queued.length, packet);
        length = queued.length;
        // Compacting this tiny RAM queue preserves arrival order for every recipient.
        std::move(inbox_.begin() + index + 1, inbox_.begin() + inbox_count_,
                  inbox_.begin() + index);
        --inbox_count_;
        return true;
    }
    return false;
}

bool LocalApiState::pop_outbound(
    std::uint8_t* packet,
    std::size_t capacity,
    std::size_t& length) {
    if (outbound_count_ == 0 || packet == nullptr) {
        return false;
    }
    const auto& queued = outbound_[outbound_head_];
    if (capacity < queued.length) {
        return false;
    }

    std::copy(
        queued.bytes.begin(),
        queued.bytes.begin() + queued.length,
        packet);
    length = queued.length;
    outbound_head_ = (outbound_head_ + 1) % outbound_.size();
    --outbound_count_;
    return true;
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

}  // namespace mesh::local_api
