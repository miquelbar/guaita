BINARY := bin/guaita
INSTALL_DIR ?= $(HOME)/.local/bin
VERSION ?= $(or $(shell git describe --tags --exact-match --match 'v[0-9]*' --dirty 2>/dev/null),dev)
BUILD_FLAGS := -trimpath -ldflags="-s -w -X main.version=$(VERSION)"

.PHONY: build install install-hooks uninstall test test-privacy lint clean run

build:
	go build $(BUILD_FLAGS) -o "$(BINARY)" .

install: build
	install -d $(INSTALL_DIR)
	install -m 755 $(BINARY) $(INSTALL_DIR)/guaita

install-hooks:
	@set -eu; \
	hooks=$$(git rev-parse --path-format=absolute --git-path hooks); \
	for hook in pre-commit pre-push; do \
		if [ -L "$$hooks/$$hook" ] || { [ -e "$$hooks/$$hook" ] && \
		   ! cmp -s "scripts/git-hooks/$$hook" "$$hooks/$$hook"; }; then \
			printf 'Existing %s hook. Add the Guaita check to that hook manually.\n' "$$hook" >&2; \
			exit 1; \
		fi; \
	done; \
	install -d "$$hooks"; \
	for hook in pre-commit pre-push; do \
		if ! cmp -s "scripts/git-hooks/$$hook" "$$hooks/$$hook" || [ ! -x "$$hooks/$$hook" ]; then \
			install -m 755 "scripts/git-hooks/$$hook" "$$hooks/$$hook"; \
		fi; \
	done

uninstall:
	rm -f $(INSTALL_DIR)/guaita

test: test-privacy
	go test ./...

test-privacy:
	python3 scripts/test-public-content.py

lint:
	go vet ./...

run:
	go run $(BUILD_FLAGS) .

clean:
	rm -rf bin/
