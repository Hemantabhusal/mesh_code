#pragma once

#include <cstddef>
#include <cstdint>

namespace mesh::routing {

struct LinkObservation {
    std::uint16_t transmissions{};
    std::uint16_t acknowledgements{};
    std::uint32_t updated_at_ms{};
};

struct RouteCandidate {
    std::uint16_t destination_node{};
    std::uint16_t relay_node{};
    LinkObservation source_to_next_hop{};
    LinkObservation relay_to_destination{};
};

struct SelectionSettings {
    std::uint32_t max_observation_age_ms{};
    float switch_margin{};
};

struct RouteSelection {
    bool found{};
    std::uint16_t destination_node{};
    std::uint16_t next_hop_node{};
    std::uint16_t relay_node{};
    float path_etx{};
};

RouteSelection select_route(
    std::uint16_t destination_node,
    const RouteCandidate* candidates,
    std::size_t candidate_count,
    std::uint16_t current_next_hop,
    std::uint32_t now_ms,
    const SelectionSettings& settings);

}  // namespace mesh::routing
