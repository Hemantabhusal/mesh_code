NODE ?= node_a
PORT ?=

.PHONY: test vet gui firmware check-port firmware-upload firmware-monitor firmware-protocol firmware-routing firmware-local-api verify mobile-aar mobile-apk mobile-install

GO ?= go
ANDROID_HOME ?= $(HOME)/Android/Sdk
NDK_HOME ?= $(ANDROID_HOME)/ndk/27.0.12077973
GOBIN ?= $(HOME)/go/bin

test:
	cd client && $(GO) test ./...

vet:
	cd client && $(GO) vet ./...

gui:
	cd client && LANG=en_US.UTF-8 LC_ALL=en_US.UTF-8 $(GO) run -tags migrated_fynedo ./cmd/mesh-gui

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
		firmware/src/protocol.cpp -o /tmp/mesh_local_api_state_test
	/tmp/mesh_local_api_state_test

verify: test vet firmware-protocol firmware-routing firmware-local-api firmware

# Android mobile targets — requires ANDROID_HOME and NDK_HOME.
mobile-aar:
	@mkdir -p android/app/libs
	ANDROID_HOME=$(ANDROID_HOME) NDK_HOME=$(NDK_HOME) PATH=$(GOBIN):$$PATH \
		bash -c 'cd client && gomobile init && GOFLAGS=-mod=mod gomobile bind -target=android -androidapi=33 -o ../android/app/libs/mesh.aar ./mobile/'

mobile-apk: mobile-aar
	cd android && ./gradlew assembleDebug

mobile-install: mobile-apk
	$(ANDROID_HOME)/platform-tools/adb install -r android/app/build/outputs/apk/debug/app-debug.apk
