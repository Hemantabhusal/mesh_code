.PHONY: test vet client firmware firmware-protocol verify

test:
	cd client && go test ./...

vet:
	cd client && go vet ./...

client:
	cd client && go run ./cmd/mesh

firmware:
	pio run --project-dir firmware

firmware-protocol:
	g++ -std=c++17 -Wall -Wextra -Wpedantic -Ifirmware/include \
		firmware/test/protocol_codec_test.cpp firmware/src/protocol.cpp \
		-o /tmp/mesh_protocol_test
	/tmp/mesh_protocol_test

verify: test vet firmware-protocol firmware
