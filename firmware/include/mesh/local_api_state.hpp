#pragma once

#include <array>
#include <cstddef>
#include <cstdint>

#include "mesh/protocol.hpp"

namespace mesh::local_api {

inline constexpr std::size_t kMaximumRegisteredClients = 2;
inline constexpr std::size_t kVolatileOutboundCapacity = 4;
inline constexpr std::size_t kVolatileInboundCapacity = 8;

using UserHash = std::array<std::uint8_t, 8>;

struct SessionToken {
    std::array<std::uint8_t, 16> bytes{};
};

enum class SubmitResult : std::uint8_t {
    Accepted,
    Unauthorized,
    InvalidPacket,
    QueueFull,
};

enum class InboxResult : std::uint8_t {
    Accepted,
    NotForNode,
    InvalidPacket,
    QueueFull,
};

class LocalApiState {
  public:
    explicit LocalApiState(std::uint16_t local_node_id);

    bool register_client(const UserHash& user_hash, const SessionToken& token);
    bool authorized(const SessionToken& token) const;
    SubmitResult submit(
        const SessionToken& token,
        const std::uint8_t* packet,
        std::size_t length);
    bool pop_outbound(
        std::uint8_t* packet,
        std::size_t capacity,
        std::size_t& length);
    InboxResult accept_inbound(const std::uint8_t* packet, std::size_t length);
    bool pop_inbound(
        const SessionToken& token,
        std::uint8_t* packet,
        std::size_t capacity,
        std::size_t& length);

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
    };

    struct InboxPacket : QueuedPacket {
        UserHash recipient_hash{};
    };

    const RegisteredClient* find_client(const SessionToken& token) const;

    std::array<RegisteredClient, kMaximumRegisteredClients> clients_{};
    std::uint16_t local_node_id_{};
    std::array<QueuedPacket, kVolatileOutboundCapacity> outbound_{};
    std::size_t outbound_head_{};
    std::size_t outbound_tail_{};
    std::size_t outbound_count_{};
    std::array<InboxPacket, kVolatileInboundCapacity> inbox_{};
    std::size_t inbox_count_{};
};

}  // namespace mesh::local_api
