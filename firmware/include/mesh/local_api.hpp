#pragma once

#include <cstddef>
#include <cstdint>

#include <WebServer.h>

#include "mesh/local_api_state.hpp"

namespace mesh::local_api {

class LocalApiService {
  public:
    LocalApiService();

    bool begin(bool radio_ready);
    void poll();
    bool pop_outbound(
        std::uint8_t* packet,
        std::size_t capacity,
        std::size_t& length);
    InboxResult accept_inbound(const std::uint8_t* packet, std::size_t length);
    std::size_t inbox_count() const;

  private:
    void handle_status();
    void handle_register();
    void handle_send();
    void handle_pull();
    void handle_not_found();

    bool authorization_token(SessionToken& token);
    void send_error(int status_code, const char* status);

    WebServer server_;
    LocalApiState state_;
    bool radio_ready_{};
};

}  // namespace mesh::local_api
