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

    if (header.type == mesh::protocol::PacketType::ContactAnnounce ||
        header.type == mesh::protocol::PacketType::ContactAccept) {
        const auto result = local_api.accept_discovery(
            packet.data(), received.length,
            static_cast<std::int16_t>(received.rssi * 10.0F));
        const char* status = "invalid";
        switch (result) {
        case mesh::local_api::DiscoveryAcceptResult::Accepted:
            status = "accepted";
            break;
        case mesh::local_api::DiscoveryAcceptResult::Duplicate:
            status = "duplicate";
            break;
        case mesh::local_api::DiscoveryAcceptResult::NotListening:
            status = "not_listening";
            break;
        case mesh::local_api::DiscoveryAcceptResult::InvalidPacket:
            status = "invalid";
            break;
        case mesh::local_api::DiscoveryAcceptResult::QueueFull:
            status = "queue_full";
            break;
        }
        Serial.printf(
            "DISCOVERY_RX type=%u message=%s source=%u status=%s rssi=%.1fdBm\n",
            static_cast<unsigned>(header.type), message_id.data(),
            header.source_node, status, received.rssi);
        start_receiving();
        return;
    }

    if (header.type == mesh::protocol::PacketType::CustodyAcknowledgement) {
        const auto result = local_api.accept_custody_ack(
            packet.data(), received.length);
        const char* status = "invalid";
        switch (result) {
        case mesh::local_api::CustodyResult::Accepted:
            status = "accepted";
            break;
        case mesh::local_api::CustodyResult::NotMatched:
            status = "not_matched";
            break;
        case mesh::local_api::CustodyResult::InvalidPacket:
            status = "invalid";
            break;
        case mesh::local_api::CustodyResult::StorageError:
            status = "storage_error";
            break;
        }
        Serial.printf(
            "CUSTODY_RX message=%s source=%u status=%s\n",
            message_id.data(),
            header.source_node,
            status);
        start_receiving();
        return;
    }

    const auto inbox_result =
        local_api.accept_inbound(packet.data(), received.length);
    bool send_custody = false;
    switch (inbox_result) {
    case mesh::local_api::InboxResult::Accepted:
        send_custody = true;
        Serial.printf(
            "DIRECT_RX_DURABLE message=%s source=%u length=%u rssi=%.1fdBm "
            "snr=%.1fdB inbox=%u\n",
            message_id.data(),
            header.source_node,
            static_cast<unsigned>(received.length),
            received.rssi,
            received.snr,
            static_cast<unsigned>(local_api.inbox_count()));
        break;
    case mesh::local_api::InboxResult::Duplicate:
        send_custody = true;
        Serial.printf(
            "DIRECT_RX_DUPLICATE message=%s source=%u\n",
            message_id.data(),
            header.source_node);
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
    case mesh::local_api::InboxResult::StorageError:
        Serial.printf("DIRECT_RX_REJECTED message=%s reason=storage_error\n", message_id.data());
        break;
    }

    if (send_custody) {
        mesh::protocol::Header custody_header{};
        std::array<std::uint8_t, mesh::protocol::kHeaderSize> custody{};
        if (!mesh::protocol::make_custody_ack(
                header, mesh::config::kNodeId, custody_header) ||
            !mesh::protocol::encode_header(
                custody_header, 0, custody.data(), custody.size()) ||
            !channel_is_available()) {
            Serial.printf("CUSTODY_TX_FAILED message=%s reason=channel\n", message_id.data());
        } else {
            const auto radio_state =
                radio_transport.transmit(custody.data(), custody.size());
            if (radio_state == RADIOLIB_ERR_NONE) {
                Serial.printf(
                    "CUSTODY_TX message=%s destination=%u\n",
                    message_id.data(),
                    custody_header.destination_node);
            } else {
                Serial.printf(
                    "CUSTODY_TX_FAILED message=%s reason=radio code=%d\n",
                    message_id.data(),
                    radio_state);
            }
        }
    }
    start_receiving();
}

void handle_local_packet() {
    std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> packet{};
    std::size_t length = 0;
    const auto now_ms = millis();
    if (!local_api.next_outbound(
            now_ms, packet.data(), packet.size(), length)) {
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
    bool transmitted = false;
    if (!channel_is_available()) {
        Serial.printf(
            "DIRECT_TX_RETRY message=%s destination=%u reason=channel_unavailable\n",
            message_id.data(),
            header.destination_node);
        start_receiving();
    } else {
        const auto radio_state = radio_transport.transmit(packet.data(), length);
        const auto duration_ms = millis() - started_at_ms;
        if (radio_state != RADIOLIB_ERR_NONE) {
            Serial.printf(
                "DIRECT_TX_RETRY message=%s destination=%u reason=radio_error "
                "code=%d duration=%lums\n",
                message_id.data(),
                header.destination_node,
                radio_state,
                static_cast<unsigned long>(duration_ms));
        } else {
            transmitted = true;
            Serial.printf(
                "DIRECT_TX message=%s destination=%u length=%u duration=%lums\n",
                message_id.data(),
                header.destination_node,
                static_cast<unsigned>(length),
                static_cast<unsigned long>(duration_ms));
        }
        start_receiving();
    }

    const auto jitter_ms = static_cast<std::uint32_t>(random(
        0, static_cast<long>(mesh::config::kRetryJitterMaximumMs + 1)));
    if (!local_api.record_outbound_attempt(
            header.type,
            header.message_id,
            now_ms,
            transmitted,
            jitter_ms)) {
        Serial.printf("OUTBOX_UPDATE_FAILED message=%s\n", message_id.data());
    }
}

// Discovery packets are ephemeral and strictly lower priority than durable
// DATA/DELIVERY_ACK traffic: this runs only when no outbound data packet is
// due, so a pairing burst can never delay a queued message transmission.
void handle_discovery_packet() {
    std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> packet{};
    std::size_t length = 0;
    const auto now_ms = millis();
    if (!local_api.next_discovery_outbound(
            now_ms, packet.data(), packet.size(), length)) {
        return;
    }

    mesh::protocol::Header header{};
    std::uint16_t payload_length = 0;
    if (!mesh::protocol::decode_header(packet.data(), length, header, payload_length) ||
        mesh::protocol::kHeaderSize + payload_length != length) {
        return;
    }

    bool transmitted = false;
    if (!channel_is_available()) {
        Serial.printf(
            "DISCOVERY_TX_RETRY type=%u destination=%u reason=channel_unavailable\n",
            static_cast<unsigned>(header.type), header.destination_node);
        start_receiving();
    } else {
        const auto radio_state = radio_transport.transmit(packet.data(), length);
        transmitted = radio_state == RADIOLIB_ERR_NONE;
        Serial.printf(
            "DISCOVERY_TX type=%u destination=%u length=%u transmitted=%s\n",
            static_cast<unsigned>(header.type), header.destination_node,
            static_cast<unsigned>(length), transmitted ? "true" : "false");
        start_receiving();
    }

    const auto jitter_ms = static_cast<std::uint32_t>(random(
        0, static_cast<long>(mesh::config::kRetryJitterMaximumMs + 1)));
    local_api.record_discovery_attempt(
        header.type, header.message_id, now_ms, transmitted, jitter_ms);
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
        Serial.println("LOCAL_SERVICE_FAILED");
    }
    Serial.println("NODE_READY");
}

void loop() {
    local_api.poll();
    handle_received_packet();
    if (local_api.has_due_outbound(millis())) {
        handle_local_packet();
    } else {
        handle_discovery_packet();
    }
    delay(1);
}
