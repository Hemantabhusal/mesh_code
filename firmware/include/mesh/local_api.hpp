#pragma once

#include <cstddef>
#include <cstdint>

#include <WebServer.h>

#include "mesh/littlefs_state_persistence.hpp"
#include "mesh/local_api_state.hpp"

namespace mesh::local_api {

struct RadioStats {
    bool have_last_rx{};
    float last_rx_rssi_dbm{};
    float last_rx_snr_db{};
    std::uint32_t last_tx_duration_ms{};
    std::uint32_t tx_packets{};
    std::uint32_t rx_packets{};
    std::uint32_t rx_crc_errors{};
    std::uint32_t cad_busy_events{};
};

class LocalApiService {
  public:
    LocalApiService();

    bool begin(bool radio_ready);
    void poll();
    bool next_outbound(
        std::uint32_t now_ms,
        std::uint8_t* packet,
        std::size_t capacity,
        std::size_t& length);
    bool record_outbound_attempt(
        protocol::PacketType type,
        const MessageId& message_id,
        std::uint32_t now_ms,
        bool transmitted,
        std::uint32_t jitter_ms);
    InboxResult accept_inbound(const std::uint8_t* packet, std::size_t length);
    CustodyResult accept_custody_ack(
        const std::uint8_t* packet,
        std::size_t length);
    DiscoveryAcceptResult accept_discovery(
        const std::uint8_t* packet,
        std::size_t length,
        std::int16_t rssi_dbm_x10);
    bool next_discovery_outbound(
        std::uint32_t now_ms,
        std::uint8_t* packet,
        std::size_t capacity,
        std::size_t& length);
    bool record_discovery_attempt(
        protocol::PacketType type,
        const MessageId& message_id,
        std::uint32_t now_ms,
        bool transmitted,
        std::uint32_t jitter_ms);
    bool has_due_outbound(std::uint32_t now_ms);
    std::size_t inbox_count() const;
    std::size_t registered_count() const;
    std::size_t queued_count() const;
    void record_rx_radio(float rssi_dbm, float snr_db);
    void record_tx_radio(std::uint32_t duration_ms);
    void record_rx_crc_error();
    void record_cad_busy();

  private:
    void handle_status();
    void handle_register();
    void handle_send();
    void handle_pull();
    void handle_pull_ack();
    void handle_outbox();
    void handle_outbox_ack();
    void handle_delivery_confirm();
    void handle_discovery_enable();
    void handle_discovery_disable();
    void handle_discovery_list();
    void handle_discovery_announce();
    void handle_discovery_accept();
    void handle_not_found();

    bool authorization_token(SessionToken& token);
    void send_error(int status_code, const char* status);

    WebServer server_;
    LittleFsStatePersistence persistence_;
    LocalApiState state_;
    bool radio_ready_{};
    RadioStats radio_stats_{};
};

}  // namespace mesh::local_api
