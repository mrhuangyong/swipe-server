GO ?= go
PREFIX ?= $(HOME)/.local/bin
.PHONY: build install test clean
build:
	cd web && npm ci --no-audit --no-fund && npm run build
	mkdir -p bin
	$(GO) build -trimpath -ldflags="-s -w" -o bin/swipe .
install: build
	mkdir -p "$(PREFIX)"
	install -m 755 bin/swipe "$(PREFIX)/swipe"
test:
	$(GO) test ./...
clean:
	rm -rf bin web/dist web/node_modules
