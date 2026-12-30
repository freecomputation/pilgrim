GO ?= go
export CGO_ENABLED := 0
export GOAMD64 := v1
export GOTOOLCHAIN := local
export GOPROXY := off
export GOWORK := off

.PHONY: all check build candidate
all: check build
check:
	$(GO) test -trimpath -buildvcs=false ./...
	$(GO) vet -buildvcs=false ./...
build:
	$(GO) build -trimpath -buildvcs=false -ldflags="-s -w" -o build/workstation-installer .
candidate: check build
	./build/workstation-installer candidate --x200
