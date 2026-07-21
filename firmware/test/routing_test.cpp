#include "mesh/routing.hpp"

#include <array>
#include <cassert>
#include <cmath>
#include <cstdint>

using mesh::routing::LinkObservation;
using mesh::routing::RouteCandidate;
using mesh::routing::RouteSelection;
using mesh::routing::SelectionSettings;

namespace {

constexpr std::uint16_t kDestination = 4;

LinkObservation link(
    std::uint16_t transmissions,
    std::uint16_t acknowledgements,
    std::uint32_t updated_at_ms = 1000) {
    return LinkObservation{transmissions, acknowledgements, updated_at_ms};
}

RouteCandidate direct(LinkObservation observation) {
    return RouteCandidate{kDestination, 0, observation, {}};
}

RouteCandidate relayed(
    std::uint16_t relay,
    LinkObservation source_to_relay,
    LinkObservation relay_to_destination) {
    return RouteCandidate{kDestination, relay, source_to_relay, relay_to_destination};
}

void assert_cost(float got, float want) {
    assert(std::fabs(got - want) < 0.0001F);
}

}  // namespace

int main() {
    constexpr SelectionSettings settings{200, 0.10F};

    {
        const std::array<RouteCandidate, 2> candidates{
            direct(link(10, 10)),
            relayed(2, link(10, 10), link(10, 10)),
        };
        const RouteSelection selected = mesh::routing::select_route(
            kDestination, candidates.data(), candidates.size(), 0, 1100, settings);
        assert(selected.found);
        assert(selected.next_hop_node == kDestination);
        assert(selected.relay_node == 0);
        assert_cost(selected.path_etx, 1.0F);
    }

    {
        const std::array<RouteCandidate, 2> candidates{
            relayed(2, link(10, 8), link(10, 8)),
            relayed(3, link(10, 10), link(10, 10)),
        };
        const RouteSelection selected = mesh::routing::select_route(
            kDestination, candidates.data(), candidates.size(), 0, 1100, settings);
        assert(selected.found);
        assert(selected.next_hop_node == 3);
        assert_cost(selected.path_etx, 2.0F);
    }

    {
        const std::array<RouteCandidate, 2> candidates{
            relayed(2, link(10, 10, 700), link(10, 10, 700)),
            relayed(3, link(10, 10, 1000), link(10, 10, 1000)),
        };
        const RouteSelection selected = mesh::routing::select_route(
            kDestination, candidates.data(), candidates.size(), 2, 1100, settings);
        assert(selected.found);
        assert(selected.next_hop_node == 3);
    }

    {
        const std::array<RouteCandidate, 2> candidates{
            relayed(2, link(10, 10), link(10, 10)),
            relayed(3, link(10, 10), link(10, 10)),
        };
        const RouteSelection selected = mesh::routing::select_route(
            kDestination, candidates.data(), candidates.size(), 0, 1100, settings);
        assert(selected.found);
        assert(selected.next_hop_node == 2);
    }

    {
        const std::array<RouteCandidate, 2> candidates{
            relayed(2, link(11, 10), link(11, 10)),
            relayed(3, link(21, 20), link(21, 20)),
        };
        const RouteSelection selected = mesh::routing::select_route(
            kDestination, candidates.data(), candidates.size(), 2, 1100, settings);
        assert(selected.found);
        assert(selected.next_hop_node == 2);
        assert_cost(selected.path_etx, 2.2F);
    }

    {
        const std::array<RouteCandidate, 2> candidates{
            relayed(2, link(10, 8), link(10, 8)),
            relayed(3, link(10, 10), link(10, 10)),
        };
        const RouteSelection selected = mesh::routing::select_route(
            kDestination, candidates.data(), candidates.size(), 2, 1100, settings);
        assert(selected.found);
        assert(selected.next_hop_node == 3);
    }

    {
        const std::array<RouteCandidate, 2> candidates{
            direct(link(5, 0)),
            relayed(2, link(10, 10), link(10, 0)),
        };
        const RouteSelection selected = mesh::routing::select_route(
            kDestination, candidates.data(), candidates.size(), 0, 1100, settings);
        assert(!selected.found);
    }

    {
        const std::array<RouteCandidate, 2> candidates{
            direct(link(10, 8)),
            RouteCandidate{5, 0, link(10, 10), {}},
        };
        const RouteSelection selected = mesh::routing::select_route(
            kDestination, candidates.data(), candidates.size(), 0, 1100, settings);
        assert(selected.found);
        assert(selected.destination_node == kDestination);
        assert_cost(selected.path_etx, 1.25F);
    }
}
