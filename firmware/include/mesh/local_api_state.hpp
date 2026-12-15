#pragma once

#include <array>
#include <cstddef>
#include <cstdint>

#include "mesh/protocol.hpp"
#include "mesh/state_persistence.hpp"

namespace mesh::local_api {

inline constexpr std::size_t kMaximumRegisteredClients = 3;
inline constexpr std::size_t kPersistentOutboundCapacity = 8;
inline constexpr std::size_t kPersistentInboundCapacity = 12;
inline constexpr std::size_t kPerUserInboxCapacity = 8;
inline constexpr std::uint8_t kFastRetryAttempts = 8;
inline constexpr std::uint32_t kInitialRetryDelayMs = 1000;
inline constexpr std::uint32_t kMaximumRetryDelayMs = 30000;
inline constexpr std::uint32_t kSlowRetryDelayMs = 5U * 60U * 1000U;
inline constexpr std::uint32_t kOutboundRetentionMs = 5U * 60U * 60U * 1000U;
inline constexpr std::size_t kMaximumSnapshotSize =
    8 + kPersistentOutboundCapacity * (8 + protocol::kMaxPacketSize) +
    kPersistentInboundCapacity * (2 + protocol::kMaxPacketSize) + 4;

// Ephemeral, RAM-only nearby pairing. Discovery traffic is a bounded burst of
// CONTACT_ANNOUNCE/CONTACT_ACCEPT packets with TTL 1; it is never persisted to
// LittleFS and never competes with durable DATA queue slots.
inline constexpr std::size_t kDiscoveryCapacity = 4;
inline constexpr std::size_t kDiscoveryOutboundCapacity = 4;
inline constexpr std::size_t kDiscoveryMaxLabelBytes = 16;
inline constexpr std::uint32_t kDiscoveryWindowMs = 120000;
inline constexpr std::uint8_t kDiscoveryAnnounceRepeats = 3;
inline constexpr std::uint8_t kDiscoveryAcceptRepeats = 2;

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

enum class DiscoverySubmitResult : std::uint8_t {
    Accepted,
    Unauthorized,
    InvalidPacket,
    QueueFull,
};

enum class DiscoveryAcceptResult : std::uint8_t {
    Accepted,
    Duplicate,
    NotListening,
    InvalidPacket,
    QueueFull,
};

struct DiscoveryPeer {
    protocol::PacketType type{};
    std::uint16_t source_node{};
    UserHash user_hash{};
    std::array<std::uint8_t, 32> public_key{};
    std::array<std::uint8_t, 16> nonce{};
    std::array<char, kDiscoveryMaxLabelBytes + 1> label{};
    std::int16_t rssi_dbm_x10{};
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

    void enable_discovery(std::uint32_t now_ms);
    void disable_discovery();
    bool discovery_active(std::uint32_t now_ms);
    DiscoverySubmitResult submit_discovery_announce(
        const SessionToken& token,
        const std::uint8_t* packet,
        std::size_t length,
        std::uint32_t now_ms);
    DiscoverySubmitResult submit_discovery_accept(
        const SessionToken& token,
        const std::uint8_t* packet,
        std::size_t length,
        std::uint32_t now_ms);
    DiscoveryAcceptResult accept_discovery(
        const std::uint8_t* packet,
        std::size_t length,
        std::uint32_t now_ms,
        std::int16_t rssi_dbm_x10);
    bool next_discovery_outbound(
        std::uint32_t now_ms,
        std::uint8_t* packet,
        std::size_t capacity,
        std::size_t& length);
    bool record_discovery_attempt(
        protocol::PacketType type,
        const MessageId& message_id,
        std::uint32_t now_ms,
        bool transmitted,
        std::uint32_t jitter_ms);
    std::size_t discovery_peers(
        const SessionToken& token,
        std::uint32_t now_ms,
        DiscoveryPeer* peers,
        std::size_t capacity);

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
        std::uint32_t active_retry_ms{};
        std::uint32_t last_attempt_ms{};
    };

    struct InboxPacket {
        std::array<std::uint8_t, protocol::kMaxPacketSize> bytes{};
        std::size_t length{};
    };

    struct DiscoveryEntry {
        bool active{};
        protocol::PacketType type{};
        std::uint16_t source_node{};
        UserHash recipient_hash{};
        UserHash user_hash{};
        std::array<std::uint8_t, 32> public_key{};
        std::array<std::uint8_t, 16> nonce{};
        std::array<char, kDiscoveryMaxLabelBytes + 1> label{};
        std::int16_t rssi_dbm_x10{};
        std::uint32_t received_ms{};
    };

    struct DiscoveryOutbound {
        std::array<std::uint8_t, protocol::kMaxPacketSize> bytes{};
        std::size_t length{};
        protocol::PacketType type{};
        MessageId message_id{};
        std::uint8_t remaining{};
        std::uint32_t next_attempt_ms{};
    };

    void expire_discovery(std::uint32_t now_ms);
    bool queue_discovery_outbound(
        const std::uint8_t* packet,
        std::size_t length,
        protocol::PacketType type,
        const MessageId& message_id,
        std::uint8_t repeats,
        std::uint32_t now_ms);
    bool remove_discovery_outbound(std::size_t index);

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
    bool discovery_enabled_{};
    std::uint32_t discovery_until_ms_{};
    std::array<DiscoveryEntry, kDiscoveryCapacity> discovery_{};
    std::array<DiscoveryOutbound, kDiscoveryOutboundCapacity> discovery_outbound_{};
    std::size_t discovery_outbound_count_{};
    std::array<std::uint8_t, kMaximumSnapshotSize> snapshot_buffer_{};
};

}  // namespace mesh::local_api
