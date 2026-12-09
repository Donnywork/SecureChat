.DEFAULT_GOAL := help
.PHONY: help build run launch check verify-package clean

help:
	@printf '%s\n' \
		'make build                 Build the desktop app (also make desktop)' \
		'make run [PROFILE=bob]     Build and launch the app in the foreground' \
		'make launch [PROFILE=bob]  Launch the existing build in the foreground' \
		'make test                  Run the Go race tests' \
		'make check                 Run the race tests, CMS round trip, and sanitizers' \
		'make smoke                 Run the native desktop smoke test' \
		'make package               Build the installer for this platform' \
		'make verify-package        Check all local installer hashes' \
		'make clean                 Remove desktop executables and compiled frontend assets'

build: desktop

run: desktop

run launch: export PROFILE := $(PROFILE)
run launch:
	@test -x build/secure-chat || { printf '%s\n' 'Desktop build missing. Run make build first.' >&2; exit 1; }
	@if [ -n "$$PROFILE" ]; then \
		exec ./build/secure-chat --profile "$$PROFILE"; \
	fi; \
	exec ./build/secure-chat

check: test cms-test sanitize

verify-package:
	cd build/packages && shasum -a 256 -c *.sha256

clean:
	rm -f build/secure-chat build/secure-chat-smoke
	rm -rf frontend/dist

.PHONY: openssl openssl-test cms-test

# cgo's build cache does not track external static archives.
native_flags = CGO_CPPFLAGS="$(CGO_CPPFLAGS) -DPQ_NATIVE_BUILD_`shasum -a 256 build/native/lib/libcrypto.a build/native/lib/libsqlcipher.a | shasum -a 256 | cut -c1-16`"

openssl: build/native/bin/openssl

build/native/bin/openssl: scripts/build-openssl.sh
	sh scripts/build-openssl.sh

openssl-test: openssl
	$(MAKE) -C build/openssl-4.1.1 test

cms-test: openssl
	sh scripts/cms-roundtrip.sh

.PHONY: sqlcipher test
sqlcipher: build/native/lib/libsqlcipher.a

build/native/lib/libsqlcipher.a: scripts/build-sqlcipher.sh build/native/bin/openssl
	sh scripts/build-sqlcipher.sh

test: openssl sqlcipher
	$(native_flags) go test -race ./...

.PHONY: frontend desktop smoke
frontend:
	cd frontend && pnpm install --frozen-lockfile && pnpm run build

TAGS = desktop,production
DESKTOP_LDFLAGS = -s -w
ifeq ($(shell uname -s),Darwin)
# Go 1.27 requires macOS Ventura. Use the same target for cgo and the static libraries.
export MACOSX_DEPLOYMENT_TARGET := 13.0
# AppKit's file chooser also needs bundle metadata when launched from Terminal.
MAC_PLIST_LDFLAGS = -extldflags "-mmacosx-version-min=$(MACOSX_DEPLOYMENT_TARGET) -Wl,-sectcreate,__TEXT,__info_plist,packaging/Info.plist"
DESKTOP_LDFLAGS += $(MAC_PLIST_LDFLAGS)
endif
ifeq ($(OS),Windows_NT)
DESKTOP_LDFLAGS += -H windowsgui
endif
ifeq ($(shell uname -s),Linux)
TAGS := $(TAGS),gtk3
endif
desktop: frontend sqlcipher
	python3 scripts/webview-overlay.py
	$(native_flags) go build -modfile=build/desktop.mod -tags '$(TAGS)' -trimpath -ldflags '$(DESKTOP_LDFLAGS)' -o build/secure-chat .

smoke: desktop
	$(native_flags) go build -modfile=build/desktop.mod -tags '$(TAGS),smoke' -trimpath -ldflags '$(MAC_PLIST_LDFLAGS)' -o build/secure-chat-smoke .
	build/secure-chat-smoke

.PHONY: package
package: desktop
	sh scripts/package.sh

.PHONY: sanitize
sanitize: openssl
	$(CC) -g -Wall -Wextra -Werror -fsanitize=address,undefined -fno-sanitize-recover=all -Ibuild/native/include -Iinternal/crypto internal/crypto/bridge.c tests/native-sanitize.c build/native/lib/libcrypto.a -o build/native-sanitize
	build/native-sanitize
