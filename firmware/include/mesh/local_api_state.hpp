#pragma once

#include <array>
#include <cstddef>
#include <cstdint>

#include "mesh/protocol.hpp"
#include "mesh/state_persistence.hpp"

namespace mesh::local_api {

inline constexpr std::size_t kMaximumRegisteredClients = 2;
inline constexpr std::size_t kPersistentOutboundCapacity = 8;
inline constexpr std::size_t kPersistentInboundCapacity = 12;
inline constexpr std::size_t kPerUserInboxCapacity = 8;
inline constexpr std::uint8_t kMaximumDeliveryAttempts = 8;
inline constexpr std::uint32_t kInitialRetryDelayMs = 1000;
inline constexpr std::uint32_t kMaximumRetryDelayMs = 30000;
inline constexpr std::size_t kMaximumSnapshotSize =
    8 + kPersistentOutboundCapacity * (4 + protocol::kMaxPacketSize) +
    kPersistentInboundCapacity * (2 + protocol::kMaxPacketSize) + 4;

// Compatibility names are retained for existing status consumers while the
// underlying records become persistent in Phase 3.
inline constexpr std::size_t kVolatileOutboundCapacity = kPersistentOutboundCapacity;
inline constexpr std::size_t kVolatileInboundCapacity = kPersistentInboundCapacity;

using UserHash = std::array<std::uint8_t, 8>;
using MessageId = std::array<std::uint8_t, 16>;

struct SessionToken {
    std::array<std::uint8_t, 16> bytes{};
};

enum class SubmitResult : std::uint8_t {
    Accepted,
    Unauthorized,
    InvalidPacket,
    QueueFull,
    StorageError,
};

enum class InboxResult : std::uint8_t {
    Accepted,
    Duplicate,
    NotForNode,
    InvalidPacket,
    QueueFull,
    StorageError,
};

enum class RemoveResult : std::uint8_t {
    Removed,
    NotFound,
    Unauthorized,
    StorageError,
};

enum class CustodyResult : std::uint8_t {
    Accepted,
    NotMatched,
    InvalidPacket,
    StorageError,
};

enum class TransportState : std::uint8_t {
    Queued = 1,
    Transmitting = 2,
    WaitingAcknowledgement = 3,
    Expired = 4,
};

struct OutboxStatus {
    MessageId message_id{};
    TransportState state{};
};

class LocalApiState {
  public:
    explicit LocalApiState(
        std::uint16_t local_node_id,
        StatePersistence* persistence = nullptr);

    bool begin();
    bool register_client(const UserHash& user_hash, const SessionToken& token);
    bool authorized(const SessionToken& token) const;
    SubmitResult submit(
        const SessionToken& token,
        const std::uint8_t* packet,
        std::size_t length);
    InboxResult accept_inbound(const std::uint8_t* packet, std::size_t length);
    CustodyResult accept_custody_ack(const std::uint8_t* packet, std::size_t length);

    bool next_outbound(
        std::uint32_t now_ms,
        std::uint8_t* packet,
        std::size_t capacity,
        std::size_t& length) const;
    bool record_outbound_attempt(
        protocol::PacketType type,
        const MessageId& message_id,
        std::uint32_t now_ms,
        bool transmitted,
        std::uint32_t jitter_ms);
    bool read_inbound(
        const SessionToken& token,
        std::size_t match_index,
        std::uint8_t* packet,
        std::size_t capacity,
        std::size_t& length) const;
    RemoveResult acknowledge_inbound(
        const SessionToken& token,
        protocol::PacketType type,
        std::uint16_t source_node,
        const MessageId& message_id);
    RemoveResult confirm_delivery(
        const SessionToken& token,
        const MessageId& message_id);
    RemoveResult acknowledge_outbox(
        const SessionToken& token,
        const MessageId& message_id);
    std::size_t outbox_statuses(
        const SessionToken& token,
        OutboxStatus* statuses,
        std::size_t capacity) const;

    std::size_t registered_count() const;
    std::size_t queued_count() const;
    std::size_t inbox_count() const;

  private:
    struct RegisteredClient {
        bool active{};
        UserHash user_hash{};
        SessionToken token{};
    };

    struct QueuedPacket {
        std::array<std::uint8_t, protocol::kMaxPacketSize> bytes{};
        std::size_t length{};
        TransportState state{TransportState::Queued};
        std::uint8_t attempts{};
        std::uint32_t next_attempt_ms{};
    };

    struct InboxPacket {
        std::array<std::uint8_t, protocol::kMaxPacketSize> bytes{};
        std::size_t length{};
    };

    const RegisteredClient* find_client(const SessionToken& token) const;
    bool persist();
    bool encode_snapshot(std::size_t& length);
    bool decode_snapshot(const std::uint8_t* encoded, std::size_t length);
    bool remove_outbound(std::size_t index);
    bool remove_inbound(std::size_t index);

    std::array<RegisteredClient, kMaximumRegisteredClients> clients_{};
    std::uint16_t local_node_id_{};
    StatePersistence* persistence_{};
    std::array<QueuedPacket, kPersistentOutboundCapacity> outbound_{};
    std::size_t outbound_count_{};
    std::array<InboxPacket, kPersistentInboundCapacity> inbox_{};
    std::size_t inbox_count_{};
    std::array<std::uint8_t, kMaximumSnapshotSize> snapshot_buffer_{};
};

}  // namespace mesh::local_api
