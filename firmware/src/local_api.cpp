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
    : server_(config::kLocalApiPort), state_(config::kNodeId) {}

bool LocalApiService::begin(bool radio_ready) {
    radio_ready_ = radio_ready;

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
    server_.onNotFound([this]() { handle_not_found(); });
    server_.begin();

    Serial.printf("WIFI_AP_READY ssid=%s ip=%s\n", ssid.c_str(), WiFi.softAPIP().toString().c_str());
    return true;
}

void LocalApiService::poll() {
    server_.handleClient();
}

bool LocalApiService::pop_outbound(
    std::uint8_t* packet,
    std::size_t capacity,
    std::size_t& length) {
    return state_.pop_outbound(packet, capacity, length);
}

InboxResult LocalApiService::accept_inbound(
    const std::uint8_t* packet,
    std::size_t length) {
    return state_.accept_inbound(packet, length);
}

std::size_t LocalApiService::inbox_count() const {
    return state_.inbox_count();
}

void LocalApiService::handle_status() {
    char response[256]{};
    std::snprintf(
        response,
        sizeof(response),
        "{\"api_version\":1,\"firmware_version\":\"%s\",\"node_id\":%u,"
        "\"radio_ready\":%s,\"registered_clients\":%u,"
        "\"volatile_queue_depth\":%u,\"volatile_inbox_depth\":%u}",
        config::kFirmwareVersion,
        config::kNodeId,
        radio_ready_ ? "true" : "false",
        static_cast<unsigned>(state_.registered_count()),
        static_cast<unsigned>(state_.queued_count()),
        static_cast<unsigned>(state_.inbox_count()));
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
        server_.send(202, kJsonContentType, "{\"status\":\"accepted_volatile\"}");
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
        if (!state_.pop_inbound(
                token, packet.data(), packet.size(), packet_length)) {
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
