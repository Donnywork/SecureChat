#include "bridge.h"
#include <assert.h>
#include <string.h>

static void release(pq_buf b) { OPENSSL_clear_free(b.p, b.n); }

int main(void) {
    pq_identity identity = {0};
    unsigned char first[32], second[32], input[] = {0, 13, 10, 255};
    pq_buf payload = {input, sizeof(input)}, signed_der = {0}, encrypted = {0};
    pq_buf opened = {0}, verified = {0}, signer = {0}, invalid = {0};
    assert(pq_generate(&identity));
    assert(pq_validate(identity.sign, identity.kem, first, second));
    assert(pq_sign(identity.sign, identity.sign_key, payload, &signed_der));
    assert(pq_encrypt(identity.kem, signed_der, &encrypted));
    assert(pq_decrypt(identity.kem, identity.kem_key, encrypted, &opened));
    assert(pq_verify(opened, &verified, &signer));
    assert(verified.n == payload.n && !memcmp(verified.p, payload.p, payload.n));
    encrypted.p[encrypted.n - 1] ^= 1;
    assert(!pq_decrypt(identity.kem, identity.kem_key, encrypted, &invalid));
    assert(!invalid.p);
    release(identity.sign); release(identity.kem);
    release(identity.sign_key); release(identity.kem_key);
    release(signed_der); release(encrypted); release(opened);
    release(verified); release(signer);
}
