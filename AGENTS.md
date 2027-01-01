# Project rules

Go CLI utilities. Every tool in this project must:

- be written in Go, following best practices and security (`gofmt`, `go vet`, error handling);
- compile on Windows, Linux and macOS — OS-specific features are isolated via build tags, with the limitation documented;
- be documented (own README + complete `-h`/`--help`);
- have tests (`go test ./...` passing);
- use semantic versioning and Conventional Commits;
- be configurable via flags and/or a config file, with sensible defaults (precedence: flag > env > config);
- support `-v`/`-vv`/`-vvv` for increasing debug verbosity;
- with no arguments, print help preceded by a header with name and version; support `--version`;
- fail cleanly: useful messages, non-zero exit code and graceful shutdown on SIGINT/SIGTERM;
- apply design patterns (GoF) only when they add clarity.

Build/install: `make install` in each tool symlinks the binary into `./bin/` at the root.
