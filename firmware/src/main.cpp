#include <Arduino.h>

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

    Serial.printf(
        "PACKET_RX source=%u destination=%u type=%u length=%u rssi=%.1fdBm snr=%.1fdB\n",
        header.source_node,
        header.destination_node,
        static_cast<unsigned>(header.type),
        static_cast<unsigned>(received.length),
        received.rssi,
        received.snr);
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
    if (!mesh::protocol::decode_header(packet.data(), length, header, payload_length)) {
        Serial.println("LOCAL_PACKET_INVALID");
        return;
    }
    Serial.printf(
        "LOCAL_PACKET_ACCEPTED source=%u destination=%u type=%u length=%u\n",
        header.source_node,
        header.destination_node,
        static_cast<unsigned>(header.type),
        static_cast<unsigned>(length));
}

}  // namespace

void setup() {
    Serial.begin(115200);
    delay(500);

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
