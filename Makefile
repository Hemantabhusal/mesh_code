NODE ?= node_a
PORT ?= /dev/ttyUSB0

.PHONY: test vet client gui firmware firmware-upload firmware-monitor firmware-protocol firmware-routing firmware-phase0 verify

test:
	cd client && go test ./...

vet:
	cd client && go vet ./...

client: gui

gui:
	cd client && LANG=en_US.UTF-8 LC_ALL=en_US.UTF-8 go run -tags migrated_fynedo ./cmd/mesh-gui

firmware:
	pio run --project-dir firmware

firmware-upload:
	pio run --project-dir firmware -e $(NODE) -t upload --upload-port $(PORT)

firmware-monitor:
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

firmware-phase0:
	g++ -std=c++17 -Wall -Wextra -Wpedantic -Ifirmware/include \
		firmware/test/phase0_probe_test.cpp firmware/src/phase0.cpp \
		-o /tmp/mesh_phase0_test
	/tmp/mesh_phase0_test

verify: test vet firmware-protocol firmware-routing firmware-phase0 firmware
