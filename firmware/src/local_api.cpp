#include "mesh/local_api.hpp"

#include <Arduino.h>
#include <WiFi.h>
#include <esp_random.h>

#include <array>
#include <cstdio>

#include "mesh/config.hpp"
#include "mesh/protocol.hpp"

namespace mesh::local_api {
namespace {

constexpr char kAuthorizationHeader[] = "Authorization";
constexpr char kBearerPrefix[] = "Bearer ";
constexpr char kJsonContentType[] = "application/json";

int hex_value(char value) {
    if (value >= '0' && value <= '9') {
        return value - '0';
    }
    if (value >= 'a' && value <= 'f') {
        return value - 'a' + 10;
    }
    if (value >= 'A' && value <= 'F') {
        return value - 'A' + 10;
    }
    return -1;
}

bool decode_hex(const String& encoded, std::uint8_t* output, std::size_t output_size) {
    if (output == nullptr || encoded.length() != output_size * 2) {
        return false;
    }
    for (std::size_t index = 0; index < output_size; ++index) {
        const int high = hex_value(encoded[index * 2]);
        const int low = hex_value(encoded[index * 2 + 1]);
        if (high < 0 || low < 0) {
            return false;
        }
        output[index] = static_cast<std::uint8_t>((high << 4) | low);
    }
    return true;
}

bool decode_hex_packet(
    const String& encoded,
    std::array<std::uint8_t, protocol::kMaxPacketSize>& packet,
    std::size_t& length) {
    if (encoded.isEmpty() || encoded.length() % 2 != 0 ||
        encoded.length() > protocol::kMaxPacketSize * 2) {
        return false;
    }
    length = encoded.length() / 2;
    return decode_hex(encoded, packet.data(), length);
}

String encode_hex(const std::uint8_t* input, std::size_t input_size) {
    constexpr char alphabet[] = "0123456789abcdef";
    String encoded;
    encoded.reserve(input_size * 2);
    for (std::size_t index = 0; index < input_size; ++index) {
        encoded += alphabet[input[index] >> 4U];
        encoded += alphabet[input[index] & 0x0fU];
    }
    return encoded;
}

}  // namespace

LocalApiService::LocalApiService()
    : server_(config::kLocalApiPort), state_(config::kNodeId, &persistence_) {}

bool LocalApiService::begin(bool radio_ready) {
    radio_ready_ = radio_ready;

    if (!persistence_.begin() || !state_.begin()) {
        Serial.println("PERSISTENCE_INIT_FAILED");
        return false;
    }

    WiFi.mode(WIFI_AP);
    const String ssid = String("MeshNode-") + config::kNodeId;
    if (!WiFi.softAP(ssid.c_str(), config::kAccessPointPassword)) {
        return false;
    }

    const char* collected_headers[] = {kAuthorizationHeader};
    server_.collectHeaders(collected_headers, 1);
    server_.on("/v1/status", HTTP_GET, [this]() { handle_status(); });
    server_.on("/v1/register", HTTP_POST, [this]() { handle_register(); });
    server_.on("/v1/send", HTTP_POST, [this]() { handle_send(); });
    server_.on("/v1/pull", HTTP_GET, [this]() { handle_pull(); });
    server_.on("/v1/pull/ack", HTTP_POST, [this]() { handle_pull_ack(); });
    server_.on("/v1/outbox", HTTP_GET, [this]() { handle_outbox(); });
    server_.on("/v1/outbox/ack", HTTP_POST, [this]() { handle_outbox_ack(); });
    server_.on("/v1/delivery/confirm", HTTP_POST, [this]() {
        handle_delivery_confirm();
    });
    server_.on("/v1/discovery/enable", HTTP_POST, [this]() { handle_discovery_enable(); });
    server_.on("/v1/discovery/disable", HTTP_POST, [this]() { handle_discovery_disable(); });
    server_.on("/v1/discovery", HTTP_GET, [this]() { handle_discovery_list(); });
    server_.on("/v1/discovery/announce", HTTP_POST, [this]() { handle_discovery_announce(); });
    server_.on("/v1/discovery/respond", HTTP_POST, [this]() { handle_discovery_accept(); });
    server_.onNotFound([this]() { handle_not_found(); });
    server_.begin();

    Serial.printf("WIFI_AP_READY ssid=%s ip=%s\n", ssid.c_str(), WiFi.softAPIP().toString().c_str());
    return true;
}

void LocalApiService::poll() {
    server_.handleClient();
}

bool LocalApiService::next_outbound(
    std::uint32_t now_ms,
    std::uint8_t* packet,
    std::size_t capacity,
    std::size_t& length) {
    return state_.next_outbound(now_ms, packet, capacity, length);
}

bool LocalApiService::record_outbound_attempt(
    protocol::PacketType type,
    const MessageId& message_id,
    std::uint32_t now_ms,
    bool transmitted,
    std::uint32_t jitter_ms) {
    return state_.record_outbound_attempt(
        type, message_id, now_ms, transmitted, jitter_ms);
}

InboxResult LocalApiService::accept_inbound(
    const std::uint8_t* packet,
    std::size_t length) {
    return state_.accept_inbound(packet, length);
}

CustodyResult LocalApiService::accept_custody_ack(
    const std::uint8_t* packet,
    std::size_t length) {
    return state_.accept_custody_ack(packet, length);
}

DiscoveryAcceptResult LocalApiService::accept_discovery(
    const std::uint8_t* packet,
    std::size_t length,
    std::int16_t rssi_dbm_x10) {
    return state_.accept_discovery(
        packet, length, static_cast<std::uint32_t>(millis()), rssi_dbm_x10);
}

bool LocalApiService::next_discovery_outbound(
    std::uint32_t now_ms,
    std::uint8_t* packet,
    std::size_t capacity,
    std::size_t& length) {
    return state_.next_discovery_outbound(now_ms, packet, capacity, length);
}

bool LocalApiService::record_discovery_attempt(
    protocol::PacketType type,
    const MessageId& message_id,
    std::uint32_t now_ms,
    bool transmitted,
    std::uint32_t jitter_ms) {
    return state_.record_discovery_attempt(
        type, message_id, now_ms, transmitted, jitter_ms);
}

bool LocalApiService::has_due_outbound(std::uint32_t now_ms) {
    std::array<std::uint8_t, protocol::kMaxPacketSize> packet{};
    std::size_t length = 0;
    return state_.next_outbound(now_ms, packet.data(), packet.size(), length);
}

std::size_t LocalApiService::inbox_count() const {
    return state_.inbox_count();
}

std::size_t LocalApiService::registered_count() const {
    return state_.registered_count();
}

std::size_t LocalApiService::queued_count() const {
    return state_.queued_count();
}

void LocalApiService::record_rx_radio(float rssi_dbm, float snr_db) {
    radio_stats_.have_last_rx = true;
    radio_stats_.last_rx_rssi_dbm = rssi_dbm;
    radio_stats_.last_rx_snr_db = snr_db;
    ++radio_stats_.rx_packets;
}

void LocalApiService::record_tx_radio(std::uint32_t duration_ms) {
    radio_stats_.last_tx_duration_ms = duration_ms;
    ++radio_stats_.tx_packets;
}

void LocalApiService::record_rx_crc_error() {
    ++radio_stats_.rx_crc_errors;
}

void LocalApiService::record_cad_busy() {
    ++radio_stats_.cad_busy_events;
}

void LocalApiService::handle_status() {
    char response[512]{};
    std::snprintf(
        response,
        sizeof(response),
        "{\"api_version\":%u,\"firmware_version\":\"%s\",\"node_id\":%u,"
        "\"radio_ready\":%s,\"registered_clients\":%u,"
        "\"persistent_queue_depth\":%u,\"persistent_inbox_depth\":%u,"
        "\"have_last_rx\":%s,\"last_rx_rssi_dbm\":%.1f,\"last_rx_snr_db\":%.1f,"
        "\"last_tx_duration_ms\":%lu,\"tx_packets\":%lu,\"rx_packets\":%lu,"
        "\"rx_crc_errors\":%lu,\"cad_busy_events\":%lu}",
        config::kLocalApiVersion,
        config::kFirmwareVersion,
        config::kNodeId,
        radio_ready_ ? "true" : "false",
        static_cast<unsigned>(state_.registered_count()),
        static_cast<unsigned>(state_.queued_count()),
        static_cast<unsigned>(state_.inbox_count()),
        radio_stats_.have_last_rx ? "true" : "false",
        static_cast<double>(radio_stats_.last_rx_rssi_dbm),
        static_cast<double>(radio_stats_.last_rx_snr_db),
        static_cast<unsigned long>(radio_stats_.last_tx_duration_ms),
        static_cast<unsigned long>(radio_stats_.tx_packets),
        static_cast<unsigned long>(radio_stats_.rx_packets),
        static_cast<unsigned long>(radio_stats_.rx_crc_errors),
        static_cast<unsigned long>(radio_stats_.cad_busy_events));
    server_.send(200, kJsonContentType, response);
}

void LocalApiService::handle_register() {
    if (!server_.hasArg("user_hash") || !server_.hasArg("client_session_id")) {
        send_error(400, "invalid_registration");
        return;
    }
    const String user_hash_value = server_.arg("user_hash");
    const String client_session_id = server_.arg("client_session_id");
    UserHash user_hash{};
    if (!decode_hex(user_hash_value, user_hash.data(), user_hash.size()) ||
        client_session_id.isEmpty() ||
        client_session_id.length() > config::kMaximumClientSessionIdLength) {
        send_error(400, "invalid_registration");
        return;
    }

    SessionToken token{};
    esp_fill_random(token.bytes.data(), token.bytes.size());
    if (!state_.register_client(user_hash, token)) {
        send_error(503, "registry_full");
        return;
    }

    const String encoded_token = encode_hex(token.bytes.data(), token.bytes.size());
    server_.send(
        201,
        kJsonContentType,
        String("{\"status\":\"registered\",\"session_token\":\"") +
            encoded_token + "\"}");
}

void LocalApiService::handle_send() {
    SessionToken token{};
    if (!authorization_token(token)) {
        send_error(401, "unauthorized");
        return;
    }
    if (!server_.hasArg("packet")) {
        send_error(400, "missing_packet");
        return;
    }

    // Form fields are text, so hex preserves opaque packets containing zero bytes.
    const String encoded_packet = server_.arg("packet");
    if (encoded_packet.length() > protocol::kMaxPacketSize * 2) {
        send_error(413, "packet_too_large");
        return;
    }
    if (encoded_packet.isEmpty() || encoded_packet.length() % 2 != 0) {
        send_error(422, "invalid_packet");
        return;
    }

    std::array<std::uint8_t, protocol::kMaxPacketSize> packet{};
    const std::size_t packet_length = encoded_packet.length() / 2;
    if (!decode_hex(encoded_packet, packet.data(), packet_length)) {
        send_error(422, "invalid_packet");
        return;
    }

    switch (state_.submit(token, packet.data(), packet_length)) {
    case SubmitResult::Accepted:
        server_.send(202, kJsonContentType, "{\"status\":\"accepted_durable\"}");
        return;
    case SubmitResult::Unauthorized:
        send_error(401, "unauthorized");
        return;
    case SubmitResult::InvalidPacket:
        send_error(422, "invalid_packet");
        return;
    case SubmitResult::QueueFull:
        send_error(503, "queue_full");
        return;
    case SubmitResult::StorageError:
        send_error(500, "storage_error");
        return;
    }
    send_error(500, "internal_error");
}

void LocalApiService::handle_pull() {
    SessionToken token{};
    if (!authorization_token(token) || !state_.authorized(token)) {
        send_error(401, "unauthorized");
        return;
    }

    String response = "{\"packets\":[";
    response.reserve(
        config::kMaximumPullBatch * protocol::kMaxPacketSize * 2 + 32);
    std::array<std::uint8_t, protocol::kMaxPacketSize> packet{};
    std::size_t pulled_count = 0;
    for (; pulled_count < config::kMaximumPullBatch; ++pulled_count) {
        std::size_t packet_length = 0;
        if (!state_.read_inbound(
                token, pulled_count, packet.data(), packet.size(), packet_length)) {
            break;
        }
        if (pulled_count != 0) {
            response += ',';
        }
        response += '"';
        response += encode_hex(packet.data(), packet_length);
        response += '"';
    }
    if (pulled_count == 0) {
        server_.send(204);
        return;
    }
    response += "]}";
    server_.send(200, kJsonContentType, response);
}

void LocalApiService::handle_pull_ack() {
    SessionToken token{};
    if (!authorization_token(token) || !state_.authorized(token)) {
        send_error(401, "unauthorized");
        return;
    }
    if (!server_.hasArg("packet_type") || !server_.hasArg("source_node") ||
        !server_.hasArg("message_id")) {
        send_error(400, "invalid_acknowledgement");
        return;
    }

    const auto packet_type_value = server_.arg("packet_type").toInt();
    const auto source_node_value = server_.arg("source_node").toInt();
    if ((packet_type_value != static_cast<long>(protocol::PacketType::Data) &&
         packet_type_value != static_cast<long>(protocol::PacketType::DeliveryAcknowledgement)) ||
        source_node_value <= 0 || source_node_value >= UINT16_MAX) {
        send_error(422, "invalid_acknowledgement");
        return;
    }
    MessageId message_id{};
    if (!decode_hex(
            server_.arg("message_id"), message_id.data(), message_id.size())) {
        send_error(422, "invalid_acknowledgement");
        return;
    }

    const auto result = state_.acknowledge_inbound(
        token,
        static_cast<protocol::PacketType>(packet_type_value),
        static_cast<std::uint16_t>(source_node_value),
        message_id);
    switch (result) {
    case RemoveResult::Removed:
        server_.send(204);
        return;
    case RemoveResult::NotFound:
        send_error(404, "packet_not_found");
        return;
    case RemoveResult::Unauthorized:
        send_error(401, "unauthorized");
        return;
    case RemoveResult::StorageError:
        send_error(500, "storage_error");
        return;
    }
}

void LocalApiService::handle_outbox() {
    SessionToken token{};
    if (!authorization_token(token) || !state_.authorized(token)) {
        send_error(401, "unauthorized");
        return;
    }

    std::array<OutboxStatus, kPersistentOutboundCapacity> statuses{};
    const auto count = state_.outbox_statuses(
        token, statuses.data(), statuses.size());
    String response = "{\"messages\":[";
    response.reserve(count * 80 + 32);
    for (std::size_t index = 0; index < count; ++index) {
        if (index != 0) {
            response += ',';
        }
        const char* state = "queued";
        switch (statuses[index].state) {
        case TransportState::Queued:
            state = "queued";
            break;
        case TransportState::Transmitting:
            state = "transmitting";
            break;
        case TransportState::WaitingAcknowledgement:
            state = "waiting_ack";
            break;
        case TransportState::Expired:
            state = "expired";
            break;
        }
        response += "{\"message_id\":\"";
        response += encode_hex(
            statuses[index].message_id.data(), statuses[index].message_id.size());
        response += "\",\"state\":\"";
        response += state;
        response += "\"}";
    }
    response += "]}";
    server_.send(200, kJsonContentType, response);
}

void LocalApiService::handle_delivery_confirm() {
    SessionToken token{};
    if (!authorization_token(token) || !state_.authorized(token)) {
        send_error(401, "unauthorized");
        return;
    }
    MessageId message_id{};
    if (!server_.hasArg("message_id") ||
        !decode_hex(
            server_.arg("message_id"), message_id.data(), message_id.size())) {
        send_error(422, "invalid_confirmation");
        return;
    }
    switch (state_.confirm_delivery(token, message_id)) {
    case RemoveResult::Removed:
        server_.send(204);
        return;
    case RemoveResult::NotFound:
        send_error(404, "message_not_found");
        return;
    case RemoveResult::Unauthorized:
        send_error(401, "unauthorized");
        return;
    case RemoveResult::StorageError:
        send_error(500, "storage_error");
        return;
    }
}

void LocalApiService::handle_outbox_ack() {
    SessionToken token{};
    if (!authorization_token(token) || !state_.authorized(token)) {
        send_error(401, "unauthorized");
        return;
    }
    MessageId message_id{};
    if (!server_.hasArg("message_id") ||
        !decode_hex(
            server_.arg("message_id"), message_id.data(), message_id.size())) {
        send_error(422, "invalid_outbox_acknowledgement");
        return;
    }
    switch (state_.acknowledge_outbox(token, message_id)) {
    case RemoveResult::Removed:
        server_.send(204);
        return;
    case RemoveResult::NotFound:
        send_error(404, "message_not_found");
        return;
    case RemoveResult::Unauthorized:
        send_error(401, "unauthorized");
        return;
    case RemoveResult::StorageError:
        send_error(500, "storage_error");
        return;
    }
}

void LocalApiService::handle_discovery_enable() {
    SessionToken token{};
    if (!authorization_token(token) || !state_.authorized(token)) {
        send_error(401, "unauthorized");
        return;
    }
    state_.enable_discovery(static_cast<std::uint32_t>(millis()));
    server_.send(204);
}

void LocalApiService::handle_discovery_disable() {
    SessionToken token{};
    if (!authorization_token(token) || !state_.authorized(token)) {
        send_error(401, "unauthorized");
        return;
    }
    state_.disable_discovery();
    server_.send(204);
}

void LocalApiService::handle_discovery_list() {
    SessionToken token{};
    if (!authorization_token(token) || !state_.authorized(token)) {
        send_error(401, "unauthorized");
        return;
    }
    const auto now_ms = static_cast<std::uint32_t>(millis());
    std::array<DiscoveryPeer, kDiscoveryCapacity> peers{};
    const auto count = state_.discovery_peers(
        token, now_ms, peers.data(), peers.size());
    String response = "{\"pairing_active\":";
    response += state_.discovery_active(now_ms) ? "true" : "false";
    response += ",\"peers\":[";
    for (std::size_t index = 0; index < count; ++index) {
        if (index != 0) {
            response += ',';
        }
        response += "{\"kind\":\"";
        response += peers[index].type == protocol::PacketType::ContactAnnounce
                        ? "announce"
                        : "accept";
        response += "\",\"source_node\":";
        response += peers[index].source_node;
        response += ",\"user_hash\":\"";
        response += encode_hex(peers[index].user_hash.data(), peers[index].user_hash.size());
        response += "\",\"public_key\":\"";
        response += encode_hex(peers[index].public_key.data(), peers[index].public_key.size());
        response += "\",\"nonce\":\"";
        response += encode_hex(peers[index].nonce.data(), peers[index].nonce.size());
        response += "\",\"label\":\"";
        response += peers[index].label.data();
        response += "\",\"rssi_dbm_x10\":";
        response += peers[index].rssi_dbm_x10;
        response += "}";
    }
    response += "]}";
    server_.send(200, kJsonContentType, response);
}

void LocalApiService::handle_discovery_announce() {
    SessionToken token{};
    if (!authorization_token(token) || !state_.authorized(token)) {
        send_error(401, "unauthorized");
        return;
    }
    if (!server_.hasArg("packet")) {
        send_error(400, "missing_packet");
        return;
    }
    std::array<std::uint8_t, protocol::kMaxPacketSize> packet{};
    std::size_t packet_length = 0;
    if (!decode_hex_packet(server_.arg("packet"), packet, packet_length)) {
        send_error(422, "invalid_packet");
        return;
    }
    switch (state_.submit_discovery_announce(
        token, packet.data(), packet_length,
        static_cast<std::uint32_t>(millis()))) {
    case DiscoverySubmitResult::Accepted:
        server_.send(202, kJsonContentType, "{\"status\":\"discovery_queued\"}");
        return;
    case DiscoverySubmitResult::Unauthorized:
        send_error(401, "unauthorized");
        return;
    case DiscoverySubmitResult::QueueFull:
        send_error(503, "discovery_queue_full");
        return;
    case DiscoverySubmitResult::InvalidPacket:
        send_error(422, "invalid_packet");
        return;
    }
}

void LocalApiService::handle_discovery_accept() {
    SessionToken token{};
    if (!authorization_token(token) || !state_.authorized(token)) {
        send_error(401, "unauthorized");
        return;
    }
    if (!server_.hasArg("packet")) {
        send_error(400, "missing_packet");
        return;
    }
    std::array<std::uint8_t, protocol::kMaxPacketSize> packet{};
    std::size_t packet_length = 0;
    if (!decode_hex_packet(server_.arg("packet"), packet, packet_length)) {
        send_error(422, "invalid_packet");
        return;
    }
    switch (state_.submit_discovery_accept(
        token, packet.data(), packet_length,
        static_cast<std::uint32_t>(millis()))) {
    case DiscoverySubmitResult::Accepted:
        server_.send(202, kJsonContentType, "{\"status\":\"discovery_queued\"}");
        return;
    case DiscoverySubmitResult::Unauthorized:
        send_error(401, "unauthorized");
        return;
    case DiscoverySubmitResult::QueueFull:
        send_error(503, "discovery_queue_full");
        return;
    case DiscoverySubmitResult::InvalidPacket:
        send_error(422, "invalid_packet");
        return;
    }
}

void LocalApiService::handle_not_found() {
    send_error(404, "not_found");
}

bool LocalApiService::authorization_token(SessionToken& token) {
    if (!server_.hasHeader(kAuthorizationHeader)) {
        return false;
    }
    const String authorization = server_.header(kAuthorizationHeader);
    if (!authorization.startsWith(kBearerPrefix)) {
        return false;
    }
    const String encoded_token = authorization.substring(sizeof(kBearerPrefix) - 1);
    return decode_hex(encoded_token, token.bytes.data(), token.bytes.size());
}

void LocalApiService::send_error(int status_code, const char* status) {
    server_.send(
        status_code,
        kJsonContentType,
        String("{\"status\":\"") + status + "\"}");
}

}  // namespace mesh::local_api
