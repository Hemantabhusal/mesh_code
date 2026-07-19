.PHONY: test vet client gui tui firmware firmware-protocol verify

test:
	cd client && go test ./...

vet:
	cd client && go vet ./...

client: gui

gui:
	cd client && LANG=en_US.UTF-8 LC_ALL=en_US.UTF-8 go run -tags migrated_fynedo ./cmd/mesh-gui

tui:
	cd client && go run ./cmd/mesh

firmware:
	pio run --project-dir firmware

firmware-protocol:
	g++ -std=c++17 -Wall -Wextra -Wpedantic -Ifirmware/include \
		firmware/test/protocol_codec_test.cpp firmware/src/protocol.cpp \
		-o /tmp/mesh_protocol_test
	/tmp/mesh_protocol_test

verify: test vet firmware-protocol firmware
