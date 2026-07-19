#include <Arduino.h>

#include "mesh/config.hpp"
#include "mesh/protocol.hpp"

void setup() {
    Serial.begin(115200);
    delay(250);

    Serial.println();
    Serial.println("Secure Offline-First LoRa Mesh Node");
    Serial.printf("Firmware: %s\n", mesh::config::kFirmwareVersion);
    Serial.printf("Node ID: %u\n", mesh::config::kNodeId);
    Serial.printf("Radio frequency: %.3f MHz\n", mesh::config::kRadioFrequencyMHz);
    Serial.printf("Practical packet limit: %u bytes\n", mesh::protocol::kMaxPacketSize);
}

void loop() {
    delay(1000);
}
