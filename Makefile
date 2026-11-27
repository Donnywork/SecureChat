.PHONY: openssl openssl-test cms-test

openssl: build/native/bin/openssl

build/native/bin/openssl: scripts/build-openssl.sh
	sh scripts/build-openssl.sh

openssl-test: openssl
	$(MAKE) -C build/openssl-4.1.0 test

cms-test: openssl
	sh scripts/cms-roundtrip.sh
