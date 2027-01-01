BIN     := vyport
GUIBIN  := vyport-gui
BINDIR  := ../bin

.PHONY: build gui test vet lint install install-gui clean cross

build:
	CGO_ENABLED=0 go build -o $(BIN) .

# GUI build requires CGO + GL/X11 dev headers (see README). On Linux the
# x11 tag avoids the wayland-client dependency; override with GUI_TAGS.
GUI_TAGS ?= gui x11

gui:
	go build -tags "$(GUI_TAGS)" -o $(GUIBIN) .

test:
	go test ./...

vet:
	go vet ./...

lint: vet
	@test -z "$$(gofmt -l .)" || (gofmt -l . && exit 1)

install: build
	ln -sf $$(pwd)/$(BIN) $(BINDIR)/$(BIN)

install-gui: gui
	ln -sf $$(pwd)/$(GUIBIN) $(BINDIR)/$(GUIBIN)

cross:
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o /dev/null .
	GOOS=darwin GOARCH=amd64 CGO_ENABLED=0 go build -o /dev/null .
	GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build -o /dev/null .

clean:
	rm -f $(BIN) $(GUIBIN)
