BIN     := vytop
BINDIR  := ../bin

.PHONY: build test vet lint install clean

build:
	go build -o $(BIN) .

test:
	go test ./...

vet:
	go vet ./...

lint: vet
	@test -z "$$(gofmt -l .)" || (gofmt -l . && exit 1)

install: build
	mkdir -p $(BINDIR)
	ln -sf ../vy_top_dashboard/$(BIN) $(BINDIR)/$(BIN)

clean:
	rm -f $(BIN)
