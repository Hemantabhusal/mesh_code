#pragma once

#include <cstddef>
#include <cstdint>

#include <RadioLib.h>

namespace mesh::radio {

enum class ChannelState : std::uint8_t {
    Free,
    Busy,
    Error,
};

enum class ReceiveState : std::uint8_t {
    NoPacket,
    Packet,
    Timeout,
    CrcError,
    Error,
};

struct ReceiveResult {
    ReceiveState state{ReceiveState::Error};
    std::size_t length{};
    float rssi{};
    float snr{};
    std::int16_t radio_code{};
};

class Sx1262Transport {
  public:
    Sx1262Transport();

    std::int16_t begin();
    std::int16_t start_receiving();
    ChannelState scan_channel(std::int16_t& radio_code);
    std::int16_t transmit(const std::uint8_t* data, std::size_t length);
    ReceiveResult poll_receive(std::uint8_t* data, std::size_t capacity);
    ReceiveResult receive(
        std::uint8_t* data,
        std::size_t capacity,
        std::uint32_t timeout_ms);

  private:
    Module module_;
    SX1262 radio_;
};

}  // namespace mesh::radio
