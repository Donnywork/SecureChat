#include <stddef.h>
#include <openssl/crypto.h>

typedef struct { unsigned char *p; int n; } pq_buf;
typedef struct { pq_buf sign, kem, sign_key, kem_key; } pq_identity;
int pq_generate(pq_identity *out);
int pq_validate(pq_buf sign, pq_buf kem, unsigned char *sign_fp, unsigned char *kem_fp);
int pq_sign(pq_buf cert, pq_buf key, pq_buf data, pq_buf *out);
int pq_verify(pq_buf data, pq_buf *content, pq_buf *cert);
int pq_encrypt(pq_buf cert, pq_buf data, pq_buf *out);
int pq_decrypt(pq_buf cert, pq_buf key, pq_buf data, pq_buf *out);
