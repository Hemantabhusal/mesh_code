#include <Arduino.h>

#include <array>
#include <cstdint>

#include "mesh/config.hpp"
#include "mesh/phase0.hpp"
#include "mesh/protocol.hpp"
#include "mesh/radio.hpp"

namespace {

mesh::radio::Sx1262Transport radio_transport;
mesh::phase0::ProbeStats probe_stats{};

std::array<char, 64> command_buffer{};
std::size_t command_length = 0;

bool probe_session_active = false;
std::uint16_t probe_destination = 0;
std::uint32_t probe_sequence = 1;
std::uint32_t next_probe_at_ms = 0;

void resume_idle_receive() {
    const auto state = radio_transport.start_receiving();
    if (state != RADIOLIB_ERR_NONE) {
        Serial.printf("RX_START_ERROR code=%d\n", state);
    }
}

void print_help() {
    Serial.println("Commands:");
    Serial.println("  probe <destination_node> <count>");
    Serial.println("  status");
    Serial.println("  help");
}

void print_radio_configuration() {
    Serial.printf("Firmware: %s\n", mesh::config::kFirmwareVersion);
    Serial.printf("Node ID: %u\n", mesh::config::kNodeId);
    Serial.printf("Frequency: %.3f MHz\n", mesh::config::kRadioFrequencyMHz);
    Serial.printf("Bandwidth: %.1f kHz\n", mesh::config::kRadioBandwidthKHz);
    Serial.printf("Spreading factor: SF%u\n", mesh::config::kRadioSpreadingFactor);
    Serial.printf("Coding rate: 4/%u\n", mesh::config::kRadioCodingRate);
    Serial.printf("TX power: %d dBm\n", mesh::config::kRadioTransmitPowerDbm);
    Serial.printf("Preamble: %u symbols\n", mesh::config::kRadioPreambleSymbols);
}

void print_probe_status() {
    Serial.printf(
        "PROBE_STATUS active=%s destination=%u requested=%lu tx=%lu ack=%lu "
        "timeout=%lu cad_busy=%lu pdr=%.2f%% avg_rtt=%.2fms min_rtt=%lums max_rtt=%lums\n",
        probe_session_active ? "true" : "false",
        probe_destination,
        static_cast<unsigned long>(probe_stats.requested),
        static_cast<unsigned long>(probe_stats.transmitted),
        static_cast<unsigned long>(probe_stats.acknowledged),
        static_cast<unsigned long>(probe_stats.timeouts),
        static_cast<unsigned long>(probe_stats.cad_busy),
        probe_stats.pdr_percent(),
        probe_stats.average_rtt_ms(),
        static_cast<unsigned long>(probe_stats.ack_rtt_min_ms),
        static_cast<unsigned long>(probe_stats.ack_rtt_max_ms));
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
        ++probe_stats.cad_busy;
        const auto backoff = random(
            mesh::config::kCadBackoffMinimumMs,
            mesh::config::kCadBackoffMaximumMs);
        Serial.printf("CAD_BUSY attempt=%u backoff=%ldms\n", attempt + 1, backoff);
        delay(backoff);
    }
    return false;
}

bool encode_header(
    const mesh::protocol::Header& header,
    std::array<std::uint8_t, mesh::protocol::kHeaderSize>& encoded) {
    return mesh::protocol::encode_header(header, 0, encoded.data(), encoded.size());
}

bool decode_header(
    const std::array<std::uint8_t, mesh::protocol::kMaxPacketSize>& encoded,
    std::size_t length,
    mesh::protocol::Header& header) {
    if (length != mesh::protocol::kHeaderSize) {
        return false;
    }
    std::uint16_t payload_length = 0;
    return mesh::protocol::decode_header(
               encoded.data(), length, header, payload_length) &&
           payload_length == 0;
}

bool send_header(const mesh::protocol::Header& header) {
    std::array<std::uint8_t, mesh::protocol::kHeaderSize> encoded{};
    if (!encode_header(header, encoded)) {
        Serial.println("PACKET_ENCODE_ERROR");
        return false;
    }
    if (!channel_is_available()) {
        return false;
    }
    const auto state = radio_transport.transmit(encoded.data(), encoded.size());
    if (state != RADIOLIB_ERR_NONE) {
        Serial.printf("TX_ERROR code=%d\n", state);
        return false;
    }
    return true;
}

void record_acknowledgement(std::uint32_t rtt_ms) {
    ++probe_stats.acknowledged;
    probe_stats.ack_rtt_total_ms += rtt_ms;
    if (probe_stats.ack_rtt_min_ms == 0 || rtt_ms < probe_stats.ack_rtt_min_ms) {
        probe_stats.ack_rtt_min_ms = rtt_ms;
    }
    if (rtt_ms > probe_stats.ack_rtt_max_ms) {
        probe_stats.ack_rtt_max_ms = rtt_ms;
    }
}

void wait_for_acknowledgement(std::uint32_t sequence, std::uint32_t sent_at_ms) {
    std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> encoded{};
    const auto received = radio_transport.receive(
        encoded.data(), encoded.size(), mesh::config::kAcknowledgementTimeoutMs);
    if (received.state == mesh::radio::ReceiveState::Timeout) {
        ++probe_stats.timeouts;
        Serial.printf("ACK_TIMEOUT sequence=%lu\n", static_cast<unsigned long>(sequence));
        return;
    }
    if (received.state != mesh::radio::ReceiveState::Packet) {
        Serial.printf("ACK_RX_ERROR code=%d\n", received.radio_code);
        return;
    }

    mesh::protocol::Header header{};
    if (!decode_header(encoded, received.length, header) ||
        !mesh::phase0::is_acknowledgement_for(
            header,
            mesh::config::kNodeId,
            probe_destination,
            sequence)) {
        Serial.printf("ACK_IGNORED length=%u\n", static_cast<unsigned>(received.length));
        return;
    }

    const auto rtt_ms = millis() - sent_at_ms;
    record_acknowledgement(rtt_ms);
    Serial.printf(
        "ACK_RX sequence=%lu source=%u rtt=%lums rssi=%.1fdBm snr=%.1fdB\n",
        static_cast<unsigned long>(sequence),
        header.source_node,
        static_cast<unsigned long>(rtt_ms),
        received.rssi,
        received.snr);
}

void send_next_probe() {
    const auto header = mesh::phase0::make_probe(
        mesh::config::kNodeId, probe_destination, probe_sequence);
    const auto sent_at_ms = millis();
    if (!send_header(header)) {
        resume_idle_receive();
        next_probe_at_ms = millis() + mesh::config::kProbeIntervalMs;
        return;
    }

    ++probe_stats.transmitted;
    Serial.printf(
        "PROBE_TX sequence=%lu destination=%u\n",
        static_cast<unsigned long>(probe_sequence),
        probe_destination);
    wait_for_acknowledgement(probe_sequence, sent_at_ms);
    resume_idle_receive();
    ++probe_sequence;

    if (probe_stats.transmitted >= probe_stats.requested) {
        probe_session_active = false;
        Serial.println("PROBE_COMPLETE");
        print_probe_status();
        return;
    }
    next_probe_at_ms = millis() + mesh::config::kProbeIntervalMs;
}

void respond_to_probe(
    const mesh::protocol::Header& probe,
    const mesh::radio::ReceiveResult& received) {
    const auto sequence = mesh::phase0::sequence_from(probe);
    Serial.printf(
        "PROBE_RX sequence=%lu source=%u rssi=%.1fdBm snr=%.1fdB\n",
        static_cast<unsigned long>(sequence),
        probe.source_node,
        received.rssi,
        received.snr);

    delay(random(20, 60));
    const auto acknowledgement =
        mesh::phase0::make_acknowledgement(probe, mesh::config::kNodeId);
    if (send_header(acknowledgement)) {
        Serial.printf(
            "ACK_TX sequence=%lu destination=%u\n",
            static_cast<unsigned long>(sequence),
            probe.source_node);
    }
}

void listen_once() {
    std::array<std::uint8_t, mesh::protocol::kMaxPacketSize> encoded{};
    const auto received = radio_transport.poll_receive(encoded.data(), encoded.size());
    if (received.state == mesh::radio::ReceiveState::NoPacket) {
        return;
    }
    if (received.state == mesh::radio::ReceiveState::CrcError) {
        Serial.println("RX_CRC_ERROR");
        resume_idle_receive();
        return;
    }
    if (received.state != mesh::radio::ReceiveState::Packet) {
        Serial.printf("RX_ERROR code=%d\n", received.radio_code);
        resume_idle_receive();
        return;
    }

    mesh::protocol::Header header{};
    if (!decode_header(encoded, received.length, header)) {
        Serial.printf("RX_INVALID length=%u\n", static_cast<unsigned>(received.length));
        resume_idle_receive();
        return;
    }
    if (mesh::phase0::is_probe_for(header, mesh::config::kNodeId)) {
        respond_to_probe(header, received);
    }
    resume_idle_receive();
}

void handle_command(const char* input) {
    const auto command = mesh::phase0::parse_command(input, mesh::config::kNodeId);
    switch (command.kind) {
        case mesh::phase0::CommandKind::Probe:
            probe_stats = {};
            probe_stats.requested = command.packet_count;
            probe_destination = command.destination_node;
            probe_sequence = 1;
            next_probe_at_ms = millis();
            probe_session_active = true;
            Serial.printf(
                "PROBE_START destination=%u count=%u\n",
                probe_destination,
                command.packet_count);
            break;
        case mesh::phase0::CommandKind::Status:
            print_radio_configuration();
            print_probe_status();
            break;
        case mesh::phase0::CommandKind::Help:
            print_help();
            break;
        case mesh::phase0::CommandKind::Invalid:
        default:
            Serial.println("Invalid command. Type 'help'.");
            break;
    }
}

void poll_serial() {
    while (Serial.available() > 0) {
        const char value = static_cast<char>(Serial.read());
        if (value == '\r') {
            continue;
        }
        if (value == '\n') {
            if (command_length == 0) {
                continue;
            }
            command_buffer[command_length] = '\0';
            handle_command(command_buffer.data());
            command_length = 0;
            continue;
        }
        if (command_length + 1 >= command_buffer.size()) {
            command_length = 0;
            Serial.println("Command too long.");
            continue;
        }
        command_buffer[command_length++] = value;
    }
}

}  // namespace

void setup() {
    Serial.begin(115200);
    delay(500);
    randomSeed(esp_random());

    Serial.println();
    Serial.println("Secure Offline-First LoRa Mesh Node - Phase 0");
    print_radio_configuration();

    const auto radio_state = radio_transport.begin();
    if (radio_state != RADIOLIB_ERR_NONE) {
        Serial.printf("RADIO_INIT_FAILED code=%d\n", radio_state);
        while (true) {
            delay(1000);
        }
    }
    Serial.println("RADIO_READY");
    resume_idle_receive();
    print_help();
}

void loop() {
    poll_serial();
    if (probe_session_active &&
        static_cast<std::int32_t>(millis() - next_probe_at_ms) >= 0) {
        send_next_probe();
        return;
    }
    listen_once();
}
