NODE ?= node_a
PORT ?=

.PHONY: test vet gui android ios pull-mobile-logs firmware check-port firmware-upload firmware-monitor firmware-protocol firmware-routing firmware-local-api verify

test:
	cd client && go test ./...

vet:
	cd client && go vet ./...

gui:
	cd client && LANG=en_US.UTF-8 LC_ALL=en_US.UTF-8 go run -tags migrated_fynedo ./cmd/mesh-gui

android:
	@command -v fyne >/dev/null 2>&1 || (echo "fyne CLI not found. Install with: go install fyne.io/tools/cmd/fyne@latest"; exit 1)
	@test -n "$(ANDROID_NDK_HOME)" || (echo "ANDROID_NDK_HOME is required (install Android NDK via sdkmanager or Android Studio)"; exit 1)
	cd client/cmd/mesh-gui && fyne package -os android/arm64

ios:
	@command -v fyne >/dev/null 2>&1 || (echo "fyne CLI not found. Install with: go install fyne.io/tools/cmd/fyne@latest"; exit 1)
	@command -v xcodebuild >/dev/null 2>&1 || (echo "Xcode is required to build iOS packages on macOS"; exit 1)
	cd client/cmd/mesh-gui && fyne package -os ios
	./client/scripts/patch_ios_plist.sh "client/cmd/mesh-gui/Mesh Chat.app/Info.plist"

pull-mobile-logs:
	@command -v adb >/dev/null 2>&1 || (echo "adb not found"; exit 1)
	adb exec-out run-as np.edu.ioe.meshclient cat files/fyne/profile/metrics.csv > mobile_metrics.csv
	@echo "Saved mobile_metrics.csv"

firmware:
	pio run --project-dir firmware

check-port:
	@test -n "$(PORT)" || (echo "PORT is required, for example PORT=/dev/ttyUSB1"; exit 1)

firmware-upload: check-port
	pio run --project-dir firmware -e $(NODE) -t upload --upload-port $(PORT)

firmware-monitor: check-port
	pio device monitor -p $(PORT) -b 115200

firmware-protocol:
	g++ -std=c++17 -Wall -Wextra -Wpedantic -Ifirmware/include \
		firmware/test/protocol_codec_test.cpp firmware/src/protocol.cpp \
		-o /tmp/mesh_protocol_test
	/tmp/mesh_protocol_test

firmware-routing:
	g++ -std=c++17 -Wall -Wextra -Wpedantic -Ifirmware/include \
		firmware/test/routing_test.cpp firmware/src/routing.cpp \
		-o /tmp/mesh_routing_test
	/tmp/mesh_routing_test

firmware-local-api:
	g++ -std=c++17 -Wall -Wextra -Wpedantic -Ifirmware/include \
		firmware/test/local_api_state_test.cpp firmware/src/local_api_state.cpp \
		firmware/src/sha256.cpp firmware/src/protocol.cpp \
		-o /tmp/mesh_local_api_state_test
	/tmp/mesh_local_api_state_test

verify: test vet firmware-protocol firmware-routing firmware-local-api firmware
