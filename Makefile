.PHONY: openssl openssl-test cms-test

# cgo's build cache does not track external static archives.
native_flags = CGO_CPPFLAGS="$(CGO_CPPFLAGS) -DPQ_NATIVE_BUILD_`shasum -a 256 build/native/lib/libcrypto.a build/native/lib/libsqlcipher.a | shasum -a 256 | cut -c1-16`"

openssl: build/native/bin/openssl

build/native/bin/openssl: scripts/build-openssl.sh scripts/openssl-fixes.lock
	sh scripts/build-openssl.sh

openssl-test: openssl
	$(MAKE) -C build/openssl-4.1.0-sc1 test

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
# AppKit's file chooser also needs bundle metadata when launched from Terminal.
MAC_PLIST_LDFLAGS = -extldflags=-Wl,-sectcreate,__TEXT,__info_plist,packaging/Info.plist
DESKTOP_LDFLAGS += $(MAC_PLIST_LDFLAGS)
endif
ifeq ($(OS),Windows_NT)
TAGS := $(TAGS),wv2runtime.error
DESKTOP_LDFLAGS += -H windowsgui
endif
ifeq ($(shell uname -s),Linux)
TAGS := $(TAGS),webkit2_41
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
