# Fail fast if this machine keeps build caches on an external SSD (~/workspace2) that isn't mounted.
_ssd := `[ ! -L ~/workspace2 ] || [ -d ~/workspace2/ ] || { echo "ERROR: SanDisk4TB SSD is not connected or is locked. Plug it in, unlock it, and retry." >&2; exit 1; }`

set shell := ["bash", "-cu"]

_default:
    @just --list

build:
    @mkdir -p bin
    go build -o bin/aircom ./cmd/aircom

test:
    go test ./...

# Pass the pi binary as an argument, e.g. just test-pi /usr/local/bin/pi.
test-pi pi_path="pi":
    go test -tags pi_integration ./internal/pidriver -run '^TestRealPiRPC$' -args -pi-path '{{pi_path}}'

fmt:
    gofmt -w cmd internal
