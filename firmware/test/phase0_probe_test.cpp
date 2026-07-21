#include "mesh/phase0.hpp"

#include <cassert>
#include <cmath>
#include <cstdint>

using mesh::phase0::CommandKind;
using mesh::phase0::ProbeStats;
using mesh::protocol::PacketType;

namespace {

void assert_near(float got, float want) {
    assert(std::fabs(got - want) < 0.001F);
}

}  // namespace

int main() {
    const auto probe = mesh::phase0::make_probe(1, 2, 42);
    assert(probe.version == mesh::protocol::kVersion2);
    assert(probe.type == PacketType::Hello);
    assert(probe.flags == mesh::protocol::kFlagAckRequested);
    assert(probe.ttl == 1);
    assert(probe.source_node == 1);
    assert(probe.destination_node == 2);
    assert(probe.next_hop_node == 2);
    assert(mesh::phase0::is_probe_for(probe, 2));
    assert(!mesh::phase0::is_probe_for(probe, 1));
    assert(mesh::phase0::sequence_from(probe) == 42);

    const auto acknowledgement = mesh::phase0::make_acknowledgement(probe, 2);
    assert(acknowledgement.type == PacketType::HopAcknowledgement);
    assert(acknowledgement.flags == 0);
    assert(acknowledgement.source_node == 2);
    assert(acknowledgement.destination_node == 1);
    assert(acknowledgement.next_hop_node == 1);
    assert(mesh::phase0::is_acknowledgement_for(acknowledgement, 1, 2, 42));
    assert(!mesh::phase0::is_acknowledgement_for(acknowledgement, 1, 3, 42));
    assert(!mesh::phase0::is_acknowledgement_for(acknowledgement, 1, 2, 43));

    auto damaged = probe;
    damaged.message_id[4] = 0;
    assert(!mesh::phase0::is_probe_for(damaged, 2));

    const auto probe_command = mesh::phase0::parse_command("probe 2 100", 1);
    assert(probe_command.kind == CommandKind::Probe);
    assert(probe_command.destination_node == 2);
    assert(probe_command.packet_count == 100);

    assert(mesh::phase0::parse_command("status", 1).kind == CommandKind::Status);
    assert(mesh::phase0::parse_command("help", 1).kind == CommandKind::Help);
    assert(mesh::phase0::parse_command("probe 1 100", 1).kind == CommandKind::Invalid);
    assert(mesh::phase0::parse_command("probe 2 0", 1).kind == CommandKind::Invalid);
    assert(mesh::phase0::parse_command("probe 2 1001", 1).kind == CommandKind::Invalid);
    assert(mesh::phase0::parse_command("probe 2 10 extra", 1).kind == CommandKind::Invalid);
    assert(mesh::phase0::parse_command("", 1).kind == CommandKind::Invalid);

    ProbeStats stats{};
    stats.requested = 100;
    stats.transmitted = 100;
    stats.acknowledged = 90;
    stats.ack_rtt_total_ms = 13500;
    stats.ack_rtt_min_ms = 120;
    stats.ack_rtt_max_ms = 190;
    assert_near(stats.pdr_percent(), 90.0F);
    assert_near(stats.average_rtt_ms(), 150.0F);

    ProbeStats empty{};
    assert_near(empty.pdr_percent(), 0.0F);
    assert_near(empty.average_rtt_ms(), 0.0F);
}
