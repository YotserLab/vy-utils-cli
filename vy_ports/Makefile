BIN     := vyport
BINDIR  := ../bin

.PHONY: build test vet lint install clean cross

build:
	CGO_ENABLED=0 go build -o $(BIN) .

test:
	go test ./...

vet:
	go vet ./...

lint: vet
	@test -z "$$(gofmt -l .)" || (gofmt -l . && exit 1)

install: build
	ln -sf $$(pwd)/$(BIN) $(BINDIR)/$(BIN)

cross:
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o /dev/null .
	GOOS=darwin GOARCH=amd64 CGO_ENABLED=0 go build -o /dev/null .
	GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build -o /dev/null .

clean:
	rm -f $(BIN)
