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
	protoc --go_out=. --go-grpc_out=. proto/plugin.proto

clean:
	rm -rf bin/
