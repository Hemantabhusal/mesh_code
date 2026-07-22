#pragma once

#include "mesh/state_persistence.hpp"

namespace mesh::local_api {

class LittleFsStatePersistence final : public StatePersistence {
  public:
    bool begin();
    LoadResult load(
        std::uint8_t* output,
        std::size_t capacity,
        std::size_t& length) override;
    bool save(const std::uint8_t* input, std::size_t length) override;

  private:
    bool ready_{};
};

}  // namespace mesh::local_api
