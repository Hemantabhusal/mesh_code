#include <Arduino.h>
#include <esp_random.h>

#include <array>
#include <cstdint>

#include "mesh/config.hpp"
#include "mesh/local_api.hpp"
#include "mesh/protocol.hpp"
#include "mesh/radio.hpp"

namespace {

mesh::radio::Sx1262Transport radio_transport;
mesh::local_api::LocalApiService local_api;

void start_receiving() {
    const auto state = radio_transport.start_receiving();
    if (state != RADIOLIB_ERR_NONE) {
        Serial.printf("RX_START_ERROR code=%d\n", state);
    }
}

void format_message_id(
    const std::array<std::uint8_t, 16>& message_id,
    std::array<char, 33>& encoded) {
    constexpr char alphabet[] = "0123456789abcdef";
    for (std::size_t index = 0; index < message_id.size(); ++index) {
        encoded[index * 2] = alphabet[message_id[index] >> 4U];
        encoded[index * 2 + 1] = alphabet[message_id[index] & 0x0fU];
    }
    encoded.back() = '\0';
}

bool channel_is_available() {
    for (std::uint8_t attempt = 0; attempt < mesh::config::kCadAttempts; ++attempt) {
        std::int16_t radio_code = 0;
        const auto state = radio_transport.scan_channel(radio_code);
        if (state == mesh::radio::ChannelState::Free) {
            return true;
        }
        if (state == mesh::radio::ChannelState::Error) {
            Serial.printf("CAD_ERROR code=%d\n", radio_code);
            return false;
        }

        const auto backoff = random(
            mesh::config::kCadBackoffMinimumMs,
            mesh::config::kCadBackoffMaximumMs);
        Serial.printf("CAD_BUSY attempt=%u backoff=%ldms\n", attempt + 1, backoff);
        delay(backoff);
    }
    return false;
}

void handle_received_packet() {
    std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> packet{};
    const auto received = radio_transport.poll_receive(packet.data(), packet.size());

    if (received.state == mesh::radio::ReceiveState::NoPacket) {
        return;
    }
    if (received.state == mesh::radio::ReceiveState::CrcError) {
        Serial.println("RX_CRC_ERROR");
        start_receiving();
        return;
    }
    if (received.state != mesh::radio::ReceiveState::Packet) {
        Serial.printf("RX_ERROR code=%d\n", received.radio_code);
        start_receiving();
        return;
    }

    mesh::protocol::Header header{};
    std::uint16_t payload_length = 0;
    const bool valid = mesh::protocol::decode_header(
        packet.data(), received.length, header, payload_length);
    if (!valid || mesh::protocol::kHeaderSize + payload_length != received.length) {
        Serial.printf("RX_INVALID length=%u\n", static_cast<unsigned>(received.length));
        start_receiving();
        return;
    }

    std::array<char, 33> message_id{};
    format_message_id(header.message_id, message_id);
    const auto inbox_result =
        local_api.accept_inbound(packet.data(), received.length);
    switch (inbox_result) {
    case mesh::local_api::InboxResult::Accepted:
        Serial.printf(
            "DIRECT_RX_STORED message=%s source=%u length=%u rssi=%.1fdBm "
            "snr=%.1fdB inbox=%u\n",
            message_id.data(),
            header.source_node,
            static_cast<unsigned>(received.length),
            received.rssi,
            received.snr,
            static_cast<unsigned>(local_api.inbox_count()));
        break;
    case mesh::local_api::InboxResult::NotForNode:
        Serial.printf(
            "DIRECT_RX_IGNORED message=%s destination=%u\n",
            message_id.data(),
            header.destination_node);
        break;
    case mesh::local_api::InboxResult::InvalidPacket:
        Serial.printf("DIRECT_RX_REJECTED message=%s reason=invalid\n", message_id.data());
        break;
    case mesh::local_api::InboxResult::QueueFull:
        Serial.printf("DIRECT_RX_DROPPED message=%s reason=inbox_full\n", message_id.data());
        break;
    }
    start_receiving();
}

void handle_local_packet() {
    std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> packet{};
    std::size_t length = 0;
    if (!local_api.pop_outbound(packet.data(), packet.size(), length)) {
        return;
    }

    mesh::protocol::Header header{};
    std::uint16_t payload_length = 0;
    if (!mesh::protocol::decode_header(packet.data(), length, header, payload_length) ||
        mesh::protocol::kHeaderSize + payload_length != length) {
        Serial.println("LOCAL_PACKET_INVALID");
        return;
    }

    std::array<char, 33> message_id{};
    format_message_id(header.message_id, message_id);
    const auto started_at_ms = millis();
    if (!channel_is_available()) {
        Serial.printf(
            "DIRECT_TX_DROPPED message=%s destination=%u reason=channel_unavailable\n",
            message_id.data(),
            header.destination_node);
        start_receiving();
        return;
    }

    const auto radio_state = radio_transport.transmit(packet.data(), length);
    const auto duration_ms = millis() - started_at_ms;
    if (radio_state != RADIOLIB_ERR_NONE) {
        Serial.printf(
            "DIRECT_TX_DROPPED message=%s destination=%u reason=radio_error "
            "code=%d duration=%lums\n",
            message_id.data(),
            header.destination_node,
            radio_state,
            static_cast<unsigned long>(duration_ms));
        start_receiving();
        return;
    }
    Serial.printf(
        "DIRECT_TX message=%s destination=%u length=%u duration=%lums\n",
        message_id.data(),
        header.destination_node,
        static_cast<unsigned>(length),
        static_cast<unsigned long>(duration_ms));
    start_receiving();
}

}  // namespace

void setup() {
    Serial.begin(115200);
    delay(500);
    randomSeed(esp_random());

    Serial.println();
    Serial.println("Secure Offline-First LoRa Mesh Node");
    Serial.printf("Firmware: %s\n", mesh::config::kFirmwareVersion);
    Serial.printf("Node ID: %u\n", mesh::config::kNodeId);
    Serial.printf("Frequency: %.3f MHz\n", mesh::config::kRadioFrequencyMHz);

    const auto state = radio_transport.begin();
    if (state != RADIOLIB_ERR_NONE) {
        Serial.printf("RADIO_INIT_FAILED code=%d\n", state);
        while (true) {
            delay(1000);
        }
    }

    start_receiving();
    if (!local_api.begin(true)) {
        Serial.println("WIFI_AP_FAILED");
    }
    Serial.println("NODE_READY");
}

void loop() {
    local_api.poll();
    handle_received_packet();
    handle_local_packet();
    delay(1);
}
