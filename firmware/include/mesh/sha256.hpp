#pragma once

#include <array>
#include <cstddef>
#include <cstdint>

namespace mesh::crypto {

// Computes SHA-256 over a single contiguous buffer. Implemented portably so
// host tests and the ESP32 target share exactly the same validation code.
void sha256(const std::uint8_t* data, std::size_t length,
            std::array<std::uint8_t, 32>& digest);

}  // namespace mesh::crypto
