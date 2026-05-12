# Makefile
.PHONY: build build-web build-all build-plugins test run proto clean

BINARY=doctord

build-web:
	cd web && npm run build

build: build-web
	go build -o bin/$(BINARY) ./cmd/doctord

build-plugins:
	go build -o plugins/collector-router/collector-router ./plugins/collector-router

build-all: build-web
	GOOS=darwin GOARCH=amd64 go build -o bin/doctord-darwin-amd64 ./cmd/doctord
	GOOS=darwin GOARCH=arm64 go build -o bin/doctord-darwin-arm64 ./cmd/doctord
	GOOS=linux GOARCH=amd64 go build -o bin/doctord-linux-amd64 ./cmd/doctord
	GOOS=windows GOARCH=amd64 go build -o bin/doctord-windows-amd64.exe ./cmd/doctord

test:
	go test ./... -v -race

run: build
	./bin/$(BINARY)

proto:
	mkdir -p proto/pluginpb
	protoc -I proto --go_out=paths=source_relative:proto/pluginpb --go-grpc_out=paths=source_relative:proto/pluginpb proto/plugin.proto

clean:
	rm -rf bin/ web/dist/
