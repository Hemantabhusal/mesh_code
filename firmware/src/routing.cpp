#include "mesh/routing.hpp"

#include <algorithm>
#include <cmath>

namespace mesh::routing {
namespace {

constexpr float kTieTolerance = 0.0001F;

struct ScoredCandidate {
    bool valid{};
    const RouteCandidate* route{};
    std::uint16_t next_hop{};
    float cost{};
};

bool fresh(
    const LinkObservation& observation,
    std::uint32_t now_ms,
    std::uint32_t max_age_ms) {
    return now_ms - observation.updated_at_ms <= max_age_ms;
}

bool link_etx(
    const LinkObservation& observation,
    std::uint32_t now_ms,
    std::uint32_t max_age_ms,
    float& etx) {
    if (observation.transmissions == 0 || observation.acknowledgements == 0 ||
        observation.acknowledgements > observation.transmissions ||
        !fresh(observation, now_ms, max_age_ms)) {
        return false;
    }

    etx = static_cast<float>(observation.transmissions) /
          static_cast<float>(observation.acknowledgements);
    return true;
}

ScoredCandidate score(
    const RouteCandidate& candidate,
    std::uint32_t now_ms,
    const SelectionSettings& settings) {
    if (candidate.destination_node == 0 ||
        candidate.relay_node == candidate.destination_node) {
        return {};
    }

    float first_link_cost = 0.0F;
    if (!link_etx(
            candidate.source_to_next_hop,
            now_ms,
            settings.max_observation_age_ms,
            first_link_cost)) {
        return {};
    }

    float path_cost = first_link_cost;
    const auto next_hop = candidate.relay_node == 0
                              ? candidate.destination_node
                              : candidate.relay_node;
    if (candidate.relay_node != 0) {
        float second_link_cost = 0.0F;
        if (!link_etx(
                candidate.relay_to_destination,
                now_ms,
                settings.max_observation_age_ms,
                second_link_cost)) {
            return {};
        }
        path_cost += second_link_cost;
    }

    return {true, &candidate, next_hop, path_cost};
}

bool better_than(const ScoredCandidate& candidate, const ScoredCandidate& current) {
    if (!current.valid) {
        return true;
    }
    if (candidate.cost < current.cost - kTieTolerance) {
        return true;
    }
    return std::fabs(candidate.cost - current.cost) <= kTieTolerance &&
           candidate.next_hop < current.next_hop;
}

RouteSelection selection_from(const ScoredCandidate& candidate) {
    if (!candidate.valid) {
        return {};
    }
    return {
        true,
        candidate.route->destination_node,
        candidate.next_hop,
        candidate.route->relay_node,
        candidate.cost,
    };
}

}  // namespace

RouteSelection select_route(
    std::uint16_t destination_node,
    const RouteCandidate* candidates,
    std::size_t candidate_count,
    std::uint16_t current_next_hop,
    std::uint32_t now_ms,
    const SelectionSettings& settings) {
    if (destination_node == 0 || candidates == nullptr || candidate_count == 0) {
        return {};
    }

    ScoredCandidate best{};
    ScoredCandidate current{};
    for (std::size_t index = 0; index < candidate_count; ++index) {
        if (candidates[index].destination_node != destination_node) {
            continue;
        }
        const auto candidate = score(candidates[index], now_ms, settings);
        if (!candidate.valid) {
            continue;
        }
        if (candidate.next_hop == current_next_hop && better_than(candidate, current)) {
            current = candidate;
        }
        if (better_than(candidate, best)) {
            best = candidate;
        }
    }

    if (!best.valid || !current.valid || best.next_hop == current.next_hop) {
        return selection_from(best);
    }

    const float margin = std::clamp(settings.switch_margin, 0.0F, 1.0F);
    const float switching_threshold = current.cost * (1.0F - margin);
    if (best.cost <= switching_threshold) {
        return selection_from(best);
    }
    return selection_from(current);
}

}  // namespace mesh::routing
