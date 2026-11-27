.PHONY: openssl openssl-test cms-test

openssl: build/native/bin/openssl

build/native/bin/openssl: scripts/build-openssl.sh
	sh scripts/build-openssl.sh

openssl-test: openssl
	$(MAKE) -C build/openssl-4.1.0 test

cms-test: openssl
	sh scripts/cms-roundtrip.sh

.PHONY: sqlcipher test
sqlcipher: build/native/lib/libsqlcipher.a

build/native/lib/libsqlcipher.a: scripts/build-sqlcipher.sh build/native/bin/openssl
	sh scripts/build-sqlcipher.sh

test: openssl sqlcipher
	go test -race ./...

.PHONY: frontend desktop smoke
frontend:
	cd frontend && npm ci --no-fund --no-audit && npm run build

TAGS = desktop,production
ifeq ($(shell uname -s),Linux)
TAGS := $(TAGS),webkit2_41
endif
desktop: frontend sqlcipher
	python3 scripts/webview-overlay.py
	go build -modfile=build/desktop.mod -tags '$(TAGS)' -trimpath -ldflags '-s -w' -o build/secure-chat .

smoke: desktop
	go build -modfile=build/desktop.mod -tags '$(TAGS),smoke' -trimpath -o build/secure-chat-smoke .
	build/secure-chat-smoke

.PHONY: package
package: desktop
	sh scripts/package.sh

.PHONY: sanitize
sanitize: openssl
	$(CC) -g -Wall -Wextra -Werror -fsanitize=address,undefined -fno-sanitize-recover=all -Ibuild/native/include -Iinternal/crypto internal/crypto/bridge.c tests/native-sanitize.c build/native/lib/libcrypto.a -o build/native-sanitize
	build/native-sanitize
