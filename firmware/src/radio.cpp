#include "mesh/radio.hpp"

#include <Arduino.h>
#include <SPI.h>

#include "mesh/config.hpp"

namespace mesh::radio {

namespace {

volatile bool packet_received = false;

void IRAM_ATTR mark_packet_received() {
    packet_received = true;
}

ReceiveResult read_received_packet(
    SX1262& radio,
    std::uint8_t* data,
    std::size_t capacity) {
    const auto packet_length = radio.getPacketLength();
    if (packet_length > capacity) {
        (void)radio.readData(data, capacity);
        return {
            ReceiveState::Error,
            packet_length,
            radio.getRSSI(),
            radio.getSNR(),
            RADIOLIB_ERR_PACKET_TOO_LONG,
        };
    }

    const auto state = radio.readData(data, packet_length);
    if (state == RADIOLIB_ERR_CRC_MISMATCH) {
        return {
            ReceiveState::CrcError,
            packet_length,
            radio.getRSSI(),
            radio.getSNR(),
            state,
        };
    }
    if (state != RADIOLIB_ERR_NONE) {
        return {ReceiveState::Error, 0, 0.0F, 0.0F, state};
    }
    return {
        ReceiveState::Packet,
        packet_length,
        radio.getRSSI(),
        radio.getSNR(),
        state,
    };
}

}  // namespace

Sx1262Transport::Sx1262Transport()
    : module_(SS, DIO0, RST_LoRa, BUSY_LoRa), radio_(&module_) {}

std::int16_t Sx1262Transport::begin() {
    SPI.begin(SCK, MISO, MOSI, SS);
    const auto state = radio_.begin(
        config::kRadioFrequencyMHz,
        config::kRadioBandwidthKHz,
        config::kRadioSpreadingFactor,
        config::kRadioCodingRate,
        RADIOLIB_SX126X_SYNC_WORD_PRIVATE,
        config::kRadioTransmitPowerDbm,
        config::kRadioPreambleSymbols,
        config::kRadioTcxoVoltage);
    if (state == RADIOLIB_ERR_NONE) {
        radio_.setPacketReceivedAction(mark_packet_received);
    }
    return state;
}

std::int16_t Sx1262Transport::start_receiving() {
    packet_received = false;
    return radio_.startReceive();
}

ChannelState Sx1262Transport::scan_channel(std::int16_t& radio_code) {
    radio_code = radio_.scanChannel();
    if (radio_code == RADIOLIB_CHANNEL_FREE) {
        return ChannelState::Free;
    }
    if (radio_code == RADIOLIB_LORA_DETECTED ||
        radio_code == RADIOLIB_PREAMBLE_DETECTED) {
        return ChannelState::Busy;
    }
    return ChannelState::Error;
}

std::int16_t Sx1262Transport::transmit(
    const std::uint8_t* data,
    std::size_t length) {
    if (data == nullptr) {
        return RADIOLIB_ERR_NULL_POINTER;
    }
    if (length == 0) {
        return RADIOLIB_ERR_PACKET_TOO_SHORT;
    }
    return radio_.transmit(data, length);
}

ReceiveResult Sx1262Transport::poll_receive(
    std::uint8_t* data,
    std::size_t capacity) {
    if (data == nullptr) {
        return {ReceiveState::Error, 0, 0.0F, 0.0F, RADIOLIB_ERR_NULL_POINTER};
    }
    if (capacity == 0) {
        return {ReceiveState::Error, 0, 0.0F, 0.0F, RADIOLIB_ERR_PACKET_TOO_SHORT};
    }
    if (!packet_received) {
        return {ReceiveState::NoPacket, 0, 0.0F, 0.0F, RADIOLIB_ERR_NONE};
    }

    packet_received = false;
    return read_received_packet(radio_, data, capacity);
}

ReceiveResult Sx1262Transport::receive(
    std::uint8_t* data,
    std::size_t capacity,
    std::uint32_t timeout_ms) {
    if (data == nullptr) {
        return {ReceiveState::Error, 0, 0.0F, 0.0F, RADIOLIB_ERR_NULL_POINTER};
    }
    if (capacity == 0) {
        return {ReceiveState::Error, 0, 0.0F, 0.0F, RADIOLIB_ERR_PACKET_TOO_SHORT};
    }

    const auto state = radio_.receive(data, capacity, timeout_ms);
    if (state == RADIOLIB_ERR_RX_TIMEOUT) {
        return {ReceiveState::Timeout, 0, 0.0F, 0.0F, state};
    }
    if (state == RADIOLIB_ERR_CRC_MISMATCH) {
        return {ReceiveState::CrcError, radio_.getPacketLength(), 0.0F, 0.0F, state};
    }
    if (state != RADIOLIB_ERR_NONE) {
        return {ReceiveState::Error, 0, 0.0F, 0.0F, state};
    }
    return {
        ReceiveState::Packet,
        radio_.getPacketLength(),
        radio_.getRSSI(),
        radio_.getSNR(),
        state,
    };
}

}  // namespace mesh::radio
