# Makefile
.PHONY: build test run proto clean

BINARY=doctord

build:
	go build -o bin/$(BINARY) ./cmd/doctord

test:
	go test ./... -v -race

run: build
	./bin/$(BINARY)

proto:
	mkdir -p proto/pluginpb
	protoc -I proto --go_out=paths=source_relative:proto/pluginpb --go-grpc_out=paths=source_relative:proto/pluginpb proto/plugin.proto

clean:
	rm -rf bin/
