PREFIX ?= $(HOME)/.local

.PHONY: build test install demo

build:
	go build -o bin/ostui .

test:
	go vet ./...
	go test -race -timeout 60s ./...

install: build
	install -Dm755 bin/ostui $(PREFIX)/bin/ostui

demo: build
	./bin/ostui --demo
