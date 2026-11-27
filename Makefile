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
