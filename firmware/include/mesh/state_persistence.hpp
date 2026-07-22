#pragma once

#include <cstddef>
#include <cstdint>

namespace mesh::local_api {

enum class LoadResult : std::uint8_t {
    NotFound,
    Loaded,
    Error,
};

// StatePersistence stores one already-validated opaque snapshot. The portable
// state machine owns its format; the ESP32 implementation owns atomic I/O.
class StatePersistence {
  public:
    virtual ~StatePersistence() = default;
    virtual LoadResult load(
        std::uint8_t* output,
        std::size_t capacity,
        std::size_t& length) = 0;
    virtual bool save(const std::uint8_t* input, std::size_t length) = 0;
};

}  // namespace mesh::local_api
