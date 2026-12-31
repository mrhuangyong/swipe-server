GO ?= go
PREFIX ?= $(HOME)/.local/bin
.PHONY: build install test clean
build:
	cd web && npm ci --no-audit --no-fund && npm run build
	mkdir -p bin
	$(GO) build -trimpath -ldflags="-s -w" -o bin/dir-serve .
install: build
	mkdir -p "$(PREFIX)"
	install -m 755 bin/dir-serve "$(PREFIX)/dir-serve"
	@legacy="$(PREFIX)/swipe"; if [ ! -e "$$legacy" ] && [ ! -L "$$legacy" ] || "$$legacy" --help 2>/dev/null | grep -q "local file browser"; then ln -sfn dir-serve "$$legacy"; else echo "Existing unrelated swipe command left unchanged"; fi
test:
	$(GO) test ./...
clean:
	rm -rf bin web/dist web/node_modules
