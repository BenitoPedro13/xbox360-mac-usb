# Requires: Homebrew `libusb` and `go` (brew install libusb go). Apple Silicon.
LIBUSB_PREFIX := $(shell brew --prefix libusb 2>/dev/null)
export CGO_ENABLED := 1
export CGO_CFLAGS  := -I$(LIBUSB_PREFIX)/include/libusb-1.0
export CGO_LDFLAGS := -L$(LIBUSB_PREFIX)/lib

BIN := bin/x360pad

.PHONY: build gamepad test dump run clean

build:
	@test -n "$(LIBUSB_PREFIX)" || (echo "libusb not found: run 'brew install libusb'" && exit 1)
	go build -o $(BIN) ./cmd/x360pad

gamepad: build
	cp $(BIN) bin/x360pad-gamepad
	codesign -s - -f --entitlements entitlements.plist bin/x360pad-gamepad
	@echo "built bin/x360pad-gamepad (ad-hoc + com.apple.developer.hid.virtual.device)"

test:
	go test ./...

dump: build
	./$(BIN) -dump

run: build
	./$(BIN) -config configs/bluestacks.json

clean:
	rm -rf bin
