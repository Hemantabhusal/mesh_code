NODE ?= node_a
PORT ?=

.PHONY: test vet gui firmware check-port firmware-upload firmware-monitor firmware-protocol firmware-routing firmware-local-api verify

test:
	cd client && go test ./...

vet:
	cd client && go vet ./...

gui:
	cd client && LANG=en_US.UTF-8 LC_ALL=en_US.UTF-8 go run -tags migrated_fynedo ./cmd/mesh-gui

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
