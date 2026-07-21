#pragma once

#include <array>
#include <cstddef>
#include <cstdint>

#include "mesh/protocol.hpp"

namespace mesh::local_api {

inline constexpr std::size_t kMaximumRegisteredClients = 2;
inline constexpr std::size_t kVolatileOutboundCapacity = 4;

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

class LocalApiState {
  public:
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

    std::size_t registered_count() const;
    std::size_t queued_count() const;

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

    const RegisteredClient* find_client(const SessionToken& token) const;

    std::array<RegisteredClient, kMaximumRegisteredClients> clients_{};
    std::array<QueuedPacket, kVolatileOutboundCapacity> outbound_{};
    std::size_t outbound_head_{};
    std::size_t outbound_tail_{};
    std::size_t outbound_count_{};
};

}  // namespace mesh::local_api
