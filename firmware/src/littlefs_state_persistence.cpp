#include "mesh/littlefs_state_persistence.hpp"

#include <LittleFS.h>
#include <Preferences.h>

namespace mesh::local_api {
namespace {

constexpr char kStatePath[] = "/mesh-state.bin";
constexpr char kTemporaryPath[] = "/mesh-state.tmp";
constexpr char kPreferencesNamespace[] = "mesh-storage";
constexpr char kInitializedKey[] = "initialized";

bool mark_initialized() {
    Preferences preferences;
    if (!preferences.begin(kPreferencesNamespace, false)) {
        return false;
    }
    const auto written = preferences.putBool(kInitializedKey, true);
    preferences.end();
    return written == sizeof(bool);
}

bool was_initialized() {
    Preferences preferences;
    if (!preferences.begin(kPreferencesNamespace, true)) {
        return false;
    }
    const auto initialized = preferences.getBool(kInitializedKey, false);
    preferences.end();
    return initialized;
}

}  // namespace

bool LittleFsStatePersistence::begin() {
    if (LittleFS.begin(false)) {
        ready_ = mark_initialized();
        return ready_;
    }
    // Format only an unprovisioned board. Once initialized, a mount failure is
    // treated as corruption and must not silently destroy queued packets.
    if (was_initialized() || !LittleFS.format() || !LittleFS.begin(false)) {
        return false;
    }
    ready_ = mark_initialized();
    return ready_;
}

LoadResult LittleFsStatePersistence::load(
    std::uint8_t* output,
    std::size_t capacity,
    std::size_t& length) {
    length = 0;
    if (!ready_ || output == nullptr) {
        return LoadResult::Error;
    }
    if (!LittleFS.exists(kStatePath)) {
        return LoadResult::NotFound;
    }

    File file = LittleFS.open(kStatePath, FILE_READ);
    if (!file) {
        return LoadResult::Error;
    }
    const auto size = static_cast<std::size_t>(file.size());
    if (size == 0 || size > capacity || file.read(output, size) != size) {
        file.close();
        return LoadResult::Error;
    }
    file.close();
    length = size;
    return LoadResult::Loaded;
}

bool LittleFsStatePersistence::save(
    const std::uint8_t* input,
    std::size_t length) {
    if (!ready_ || input == nullptr || length == 0) {
        return false;
    }

    // FILE_WRITE creates or truncates the temporary snapshot, including one
    // left behind by an interrupted save. A preflight exists/remove call is
    // intentionally avoided because this ESP32 VFS logs missing files as errors.
    File temporary = LittleFS.open(kTemporaryPath, FILE_WRITE);
    if (!temporary) {
        return false;
    }
    const bool written = temporary.write(input, length) == length;
    temporary.flush();
    temporary.close();
    if (!written) {
        LittleFS.remove(kTemporaryPath);
        return false;
    }
    if (!LittleFS.rename(kTemporaryPath, kStatePath)) {
        LittleFS.remove(kTemporaryPath);
        return false;
    }
    return true;
}

}  // namespace mesh::local_api
