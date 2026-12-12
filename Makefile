# Requires: Homebrew `libusb` and `go` (brew install libusb go). Apple Silicon.
LIBUSB_PREFIX := $(shell brew --prefix libusb 2>/dev/null)
export CGO_ENABLED := 1
export CGO_CFLAGS  := -I$(LIBUSB_PREFIX)/include/libusb-1.0
export CGO_LDFLAGS := -L$(LIBUSB_PREFIX)/lib

BIN := bin/x360pad

.PHONY: build test dump run clean

build:
	@test -n "$(LIBUSB_PREFIX)" || (echo "libusb not found: run 'brew install libusb'" && exit 1)
	go build -o $(BIN) ./cmd/x360pad

test:
	go test ./...

dump: build
	./$(BIN) -dump

run: build
	./$(BIN) -config configs/bluestacks.json

clean:
	rm -rf bin
