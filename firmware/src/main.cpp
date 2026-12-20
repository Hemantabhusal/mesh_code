#include <Arduino.h>
#include <U8g2lib.h>
#include <esp_random.h>

#include <array>
#include <cstdio>
#include <cstdint>
#include <cstring>

#include "mesh/config.hpp"
#include "mesh/local_api.hpp"
#include "mesh/protocol.hpp"
#include "mesh/radio.hpp"

namespace {

mesh::radio::Sx1262Transport radio_transport;
mesh::local_api::LocalApiService local_api;

// Onboard SSD1306 OLED (Heltec WiFi LoRa 32 V3): SW I2C on GPIO17/18, RST 21.
constexpr std::uint8_t kOledSdaPin = 17;
constexpr std::uint8_t kOledSclPin = 18;
constexpr std::uint8_t kOledResetPin = 21;
constexpr std::uint8_t kVextPin = 36;
constexpr std::uint8_t kUserButtonPin = 0;

U8G2_SSD1306_128X64_NONAME_F_SW_I2C u8g2(U8G2_R0, kOledSclPin, kOledSdaPin, kOledResetPin);

bool local_api_ready = false;
float last_rx_rssi_dbm = 0.0F;
bool have_last_rx = false;
std::uint8_t display_page = 0;
std::uint32_t last_display_ms = 0;
std::uint32_t last_page_ms = 0;
std::uint32_t last_button_ms = 0;
bool button_was_down = false;
char display_signature[96] = {};

void init_display() {
    pinMode(kVextPin, OUTPUT);
    digitalWrite(kVextPin, LOW);
    pinMode(kUserButtonPin, INPUT_PULLUP);
    u8g2.begin();
    u8g2.setPowerSave(0);
    Serial.println("OLED_READY");
}

void draw_display_header(const char* title) {
    u8g2.setDrawColor(1);
    u8g2.drawBox(0, 0, 128, 15);
    u8g2.setDrawColor(0);
    u8g2.setFont(u8g2_font_6x10_tf);
    u8g2.drawStr(4, 11, title);
    u8g2.setDrawColor(1);
}

void draw_antenna_icon(std::int16_t x, std::int16_t y) {
    u8g2.drawDisc(x, y, 2);
    u8g2.drawArc(x, y, 6, 200, 340);
    u8g2.drawArc(x, y, 10, 200, 340);
    u8g2.drawArc(x, y, 14, 205, 335);
}

void update_display() {
    const auto now_ms = millis();
    const bool button_down = digitalRead(kUserButtonPin) == LOW;
    bool force = false;
    if (button_down && !button_was_down && now_ms - last_button_ms > 250) {
        display_page = static_cast<std::uint8_t>((display_page + 1) % 3);
        last_button_ms = now_ms;
        last_page_ms = now_ms;
        force = true;
    }
    button_was_down = button_down;
    if (!force && last_display_ms != 0 && now_ms - last_display_ms < 1000) {
        return;
    }
    if (last_display_ms == 0) {
        last_page_ms = now_ms;
    } else if (!force && now_ms - last_page_ms >= 6000) {
        display_page = static_cast<std::uint8_t>((display_page + 1) % 3);
        last_page_ms = now_ms;
        force = true;
    }

    const auto clients = local_api.registered_count();
    const auto queued = local_api.queued_count();
    const auto inbox = local_api.inbox_count();
    char signature[96]{};
    std::snprintf(
        signature, sizeof(signature), "%u:%u:%zu:%zu:%zu:%d:%d",
        static_cast<unsigned>(display_page), static_cast<unsigned>(mesh::config::kNodeId),
        clients, queued, inbox, local_api_ready ? 1 : 0,
        have_last_rx ? static_cast<int>(last_rx_rssi_dbm) : 0);
    if (!force && std::strcmp(signature, display_signature) == 0) {
        last_display_ms = now_ms;
        return;
    }
    std::snprintf(display_signature, sizeof(display_signature), "%s", signature);

    char title[24]{};
    char line[32]{};
    u8g2.clearBuffer();
    if (display_page == 0) {
        std::snprintf(title, sizeof(title), "MESHNODE-%u", static_cast<unsigned>(mesh::config::kNodeId));
        draw_display_header(title);
        u8g2.setFont(u8g2_font_helvB24_tf);
        std::snprintf(line, sizeof(line), "%u", static_cast<unsigned>(mesh::config::kNodeId));
        u8g2.drawStr(4, 42, line);
        u8g2.setFont(u8g2_font_6x10_tf);
        u8g2.drawStr(40, 24, local_api_ready ? "AP ONLINE" : "AP STARTING");
        u8g2.drawStr(40, 36, "192.168.4.1");
        std::snprintf(line, sizeof(line), "CLIENTS %zu/%zu", clients, mesh::local_api::kMaximumRegisteredClients);
        u8g2.drawStr(40, 48, line);
        draw_antenna_icon(114, 38);
    } else if (display_page == 1) {
        draw_display_header("RADIO");
        u8g2.setFont(u8g2_font_6x10_tf);
        std::snprintf(line, sizeof(line), "FREQ  %.1f MHz", static_cast<double>(mesh::config::kRadioFrequencyMHz));
        u8g2.drawStr(6, 28, line);
        std::snprintf(line, sizeof(line), "BW    %.0f kHz  SF%u", static_cast<double>(mesh::config::kRadioBandwidthKHz), static_cast<unsigned>(mesh::config::kRadioSpreadingFactor));
        u8g2.drawStr(6, 40, line);
        std::snprintf(line, sizeof(line), "CR    4/%u  PWR %ddBm", static_cast<unsigned>(mesh::config::kRadioCodingRate), static_cast<int>(mesh::config::kRadioTransmitPowerDbm));
        u8g2.drawStr(6, 52, line);
        u8g2.drawStr(6, 63, "SYNC  PRIVATE  PRE 8");
    } else {
        draw_display_header("STATUS");
        u8g2.setFont(u8g2_font_6x10_tf);
        std::snprintf(line, sizeof(line), "CLIENTS %zu/%zu", clients, mesh::local_api::kMaximumRegisteredClients);
        u8g2.drawStr(6, 28, line);
        std::snprintf(line, sizeof(line), "QUEUE   %zu/%zu", queued, mesh::local_api::kPersistentOutboundCapacity);
        u8g2.drawStr(6, 40, line);
        std::snprintf(line, sizeof(line), "INBOX   %zu/%zu", inbox, mesh::local_api::kPersistentInboundCapacity);
        u8g2.drawStr(6, 52, line);
        if (have_last_rx) {
            std::snprintf(line, sizeof(line), "LAST RX %.0f dBm", static_cast<double>(last_rx_rssi_dbm));
        } else {
            std::snprintf(line, sizeof(line), "LAST RX --");
        }
        u8g2.drawStr(6, 63, line);
    }
    u8g2.sendBuffer();
    last_display_ms = now_ms;
}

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
        local_api.record_cad_busy();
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
        local_api.record_rx_crc_error();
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
    last_rx_rssi_dbm = received.rssi;
    have_last_rx = true;
    local_api.record_rx_radio(received.rssi, received.snr);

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
            const auto custody_started_ms = millis();
            const auto radio_state =
                radio_transport.transmit(custody.data(), custody.size());
            if (radio_state == RADIOLIB_ERR_NONE) {
                local_api.record_tx_radio(static_cast<std::uint32_t>(millis() - custody_started_ms));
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
            local_api.record_tx_radio(static_cast<std::uint32_t>(duration_ms));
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
        const auto disc_started_ms = millis();
        const auto radio_state = radio_transport.transmit(packet.data(), length);
        transmitted = radio_state == RADIOLIB_ERR_NONE;
        if (transmitted) {
            local_api.record_tx_radio(static_cast<std::uint32_t>(millis() - disc_started_ms));
        }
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

    init_display();

    const auto state = radio_transport.begin();
    if (state != RADIOLIB_ERR_NONE) {
        Serial.printf("RADIO_INIT_FAILED code=%d\n", state);
        while (true) {
            delay(1000);
        }
    }

    start_receiving();
    local_api_ready = local_api.begin(true);
    if (!local_api_ready) {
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
    update_display();
    delay(1);
}
