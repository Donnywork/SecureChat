#include "bridge.h"
#include <openssl/cms.h>
#include <openssl/err.h>
#include <openssl/rand.h>
#include <openssl/x509v3.h>

// DER buffers returned to Go are allocated by OpenSSL. Go clears and frees
// every output, including partial results after failure.
static EVP_PKEY *private_key(pq_buf der) {
  const unsigned char *p = der.p;
  PKCS8_PRIV_KEY_INFO *info = d2i_PKCS8_PRIV_KEY_INFO(NULL, &p, der.n);
  EVP_PKEY *key = info && p == der.p + der.n ? EVP_PKCS82PKEY(info) : NULL;
  PKCS8_PRIV_KEY_INFO_free(info);
  return key;
}

static int encode_key(EVP_PKEY *key, pq_buf *out) {
  PKCS8_PRIV_KEY_INFO *info = EVP_PKEY2PKCS8(key);
  if (info)
    out->n = i2d_PKCS8_PRIV_KEY_INFO(info, &out->p);
  PKCS8_PRIV_KEY_INFO_free(info);
  return out->n > 0;
}

static X509 *certificate(pq_buf der) {
  const unsigned char *p = der.p;
  X509 *x = d2i_X509(NULL, &p, der.n);
  if (x && p != der.p + der.n) {
    X509_free(x);
    return NULL;
  }
  return x;
}

static int extension(X509 *cert, X509 *issuer, int nid, const char *value) {
  X509V3_CTX ctx;
  X509V3_set_ctx(&ctx, issuer, cert, NULL, NULL, 0);
  X509_EXTENSION *ext = X509V3_EXT_conf_nid(NULL, &ctx, nid, value);
  int ok = ext && X509_add_ext(cert, ext, -1);
  X509_EXTENSION_free(ext);
  return ok;
}

static X509 *issue(EVP_PKEY *subject, X509 *parent, EVP_PKEY *signer) {
  X509 *x = X509_new(), *issuer = parent ? parent : x;
  X509_NAME *name = X509_NAME_new();
  unsigned char serial[16];
  BIGNUM *bn = NULL;
  const char *role = parent ? "encryption" : "signing";
  if (!x || !name || !RAND_bytes(serial, sizeof(serial)) ||
      !(bn = BN_bin2bn(serial, sizeof(serial), NULL)) ||
      !BN_to_ASN1_INTEGER(bn, X509_get_serialNumber(x)) ||
      !X509_set_version(x, 2) ||
      !X509_gmtime_adj(X509_getm_notBefore(x), -300) ||
      !X509_time_adj_ex(X509_getm_notAfter(x), 3650, 0, NULL) ||
      !X509_NAME_add_entry_by_txt(name, "CN", MBSTRING_ASC,
                                  (const unsigned char *)role, -1, -1, 0) ||
      !X509_set_subject_name(x, name) ||
      !X509_set_issuer_name(x, X509_get_subject_name(issuer)) ||
      !X509_set_pubkey(x, subject) ||
      !extension(x, issuer, NID_basic_constraints,
                 parent ? "critical,CA:FALSE" : "critical,CA:TRUE,pathlen:0") ||
      !extension(x, issuer, NID_key_usage,
                 parent ? "critical,keyEncipherment"
                        : "critical,digitalSignature,keyCertSign") ||
      !extension(x, issuer, NID_subject_key_identifier, "hash") ||
      (parent &&
       !extension(x, issuer, NID_authority_key_identifier, "keyid:always")) ||
      !X509_sign(x, signer, NULL)) {
    X509_free(x);
    x = NULL;
  }
  X509_NAME_free(name);
  BN_free(bn);
  return x;
}

int pq_generate(pq_identity *out) {
  EVP_PKEY *sign = EVP_PKEY_Q_keygen(NULL, NULL, "ML-DSA-65");
  EVP_PKEY *kem = EVP_PKEY_Q_keygen(NULL, NULL, "ML-KEM-768");
  X509 *root = sign ? issue(sign, NULL, sign) : NULL;
  X509 *leaf = root && kem ? issue(kem, root, sign) : NULL;
  int ok = leaf && (out->sign.n = i2d_X509(root, &out->sign.p)) > 0 &&
           (out->kem.n = i2d_X509(leaf, &out->kem.p)) > 0 &&
           encode_key(sign, &out->sign_key) && encode_key(kem, &out->kem_key);
  X509_free(root);
  X509_free(leaf);
  EVP_PKEY_free(sign);
  EVP_PKEY_free(kem);
  ERR_clear_error();
  return ok;
}

static int critical(X509 *x, int nid) {
  int i = X509_get_ext_by_NID(x, nid, -1);
  return i >= 0 && X509_EXTENSION_get_critical(X509_get_ext(x, i));
}

static int profile(X509 *x, int leaf, int archived) {
  return x && X509_get_version(x) == 2 &&
         X509_get_signature_nid(x) == NID_ML_DSA_65 && X509_get0_pubkey(x) &&
         EVP_PKEY_is_a(X509_get0_pubkey(x),
                       leaf ? "ML-KEM-768" : "ML-DSA-65") &&
         X509_get_key_usage(x) ==
             (leaf ? KU_KEY_ENCIPHERMENT
                   : KU_DIGITAL_SIGNATURE | KU_KEY_CERT_SIGN) &&
         critical(x, NID_key_usage) && critical(x, NID_basic_constraints) &&
         X509_get0_subject_key_id(x) &&
         (leaf ? !X509_check_ca(x) : X509_get_pathlen(x) == 0) &&
         (archived ||
          (ASN1_TIME_cmp_time_t(X509_get0_notBefore(x), time(NULL)) == -1 &&
           ASN1_TIME_cmp_time_t(X509_get0_notAfter(x), time(NULL)) == 1));
}

static X509_STORE *trust(X509 *sign, int archived) {
  X509_STORE *store = X509_STORE_new();
  if (!store ||
      !X509_STORE_set_flags(
          store, X509_V_FLAG_X509_STRICT | X509_V_FLAG_CHECK_SS_SIGNATURE |
                     (archived ? X509_V_FLAG_NO_CHECK_TIME : 0)) ||
      !X509_STORE_add_cert(store, sign)) {
    X509_STORE_free(store);
    return NULL;
  }
  return store;
}

static int fingerprint(X509 *x, unsigned char *digest) {
  unsigned char *der = NULL;
  int n = i2d_X509_PUBKEY(X509_get_X509_PUBKEY(x), &der);
  int ok = n > 0 && EVP_Digest(der, n, digest, NULL, EVP_sha256(), NULL);
  OPENSSL_free(der);
  return ok;
}

int pq_key_matches(pq_buf cert, pq_buf priv) {
  X509 *x = certificate(cert);
  EVP_PKEY *key = private_key(priv);
  int ok = x && key && X509_check_private_key(x, key) == 1;
  X509_free(x);
  EVP_PKEY_free(key);
  ERR_clear_error();
  return ok;
}

int pq_validate(pq_buf sign, pq_buf kem, unsigned char *sfp, unsigned char *kfp,
                int archived) {
  X509 *root = certificate(sign), *leaf = certificate(kem);
  X509_STORE *store = root ? trust(root, archived) : NULL;
  X509_STORE_CTX *ctx = X509_STORE_CTX_new();
  int ok = ctx && store && profile(root, 0, archived) &&
           profile(leaf, 1, archived) && X509_self_signed(root, 1) == 1 &&
           X509_get0_authority_key_id(leaf) &&
           X509_STORE_CTX_init(ctx, store, leaf, NULL) &&
           X509_verify_cert(ctx) == 1 &&
           sk_X509_num(X509_STORE_CTX_get0_chain(ctx)) == 2 &&
           fingerprint(root, sfp) && fingerprint(leaf, kfp);
  X509_STORE_CTX_free(ctx);
  X509_STORE_free(store);
  X509_free(root);
  X509_free(leaf);
  ERR_clear_error();
  return ok;
}

static BIO *input(pq_buf data) {
  return BIO_new_mem_buf(data.n ? (void *)data.p : (void *)"", data.n);
}

static int copy_bio(BIO *bio, pq_buf *out) {
  char *p;
  long n = BIO_get_mem_data(bio, &p);
  if (n < 0 || n > INT_MAX)
    return 0;
  out->n = (int)n;
  return !n || (out->p = OPENSSL_memdup(p, n)) != NULL;
}

int pq_sign(pq_buf cert, pq_buf priv, pq_buf data, pq_buf *out) {
  X509 *x = certificate(cert);
  EVP_PKEY *key = private_key(priv);
  BIO *in = input(data);
  CMS_ContentInfo *cms =
      CMS_sign(NULL, NULL, NULL, NULL, CMS_BINARY | CMS_PARTIAL);
  int ok = x && key && in && cms && profile(x, 0, 0) &&
           CMS_add1_signer(cms, x, key, EVP_sha512(), CMS_NOSMIMECAP) &&
           CMS_final(cms, in, NULL, CMS_BINARY) &&
           (out->n = i2d_CMS_ContentInfo(cms, &out->p)) > 0;
  CMS_ContentInfo_free(cms);
  BIO_free(in);
  EVP_PKEY_free(key);
  X509_free(x);
  ERR_clear_error();
  return ok;
}

int pq_verify(pq_buf data, pq_buf *content, pq_buf *cert, int archived) {
  const unsigned char *p = data.p;
  CMS_ContentInfo *cms = d2i_CMS_ContentInfo(NULL, &p, data.n);
  STACK_OF(X509) *certs = cms ? CMS_get1_certs(cms) : NULL;
  X509 *x = sk_X509_num(certs) == 1 ? sk_X509_value(certs, 0) : NULL;
  X509_STORE *store = x ? trust(x, archived) : NULL;
  BIO *buf = BIO_new(BIO_s_mem());
  int ok =
      store && buf && profile(x, 0, archived) && X509_self_signed(x, 1) == 1 &&
      CMS_verify(cms, certs, store, NULL, buf, CMS_BINARY | CMS_NOINTERN) &&
      (cert->n = i2d_X509(x, &cert->p)) > 0 && copy_bio(buf, content);
  BIO_free(buf);
  X509_STORE_free(store);
  sk_X509_pop_free(certs, X509_free);
  CMS_ContentInfo_free(cms);
  ERR_clear_error();
  return ok;
}

int pq_encrypt(pq_buf cert, pq_buf data, pq_buf *out) {
  X509 *x = certificate(cert);
  BIO *in = input(data);
  CMS_ContentInfo *cms = CMS_AuthEnvelopedData_create(EVP_aes_256_gcm());
  int ok = cms && in && profile(x, 1, 0) &&
           CMS_add1_recipient_cert(cms, x, CMS_USE_KEYID) &&
           CMS_set_detached(cms, 0) && CMS_final(cms, in, NULL, CMS_BINARY) &&
           (out->n = i2d_CMS_ContentInfo(cms, &out->p)) > 0;
  CMS_ContentInfo_free(cms);
  BIO_free(in);
  X509_free(x);
  ERR_clear_error();
  return ok;
}

int pq_decrypt(pq_buf cert, pq_buf priv, pq_buf data, pq_buf *out) {
  const unsigned char *p = data.p;
  CMS_ContentInfo *cms = d2i_CMS_ContentInfo(NULL, &p, data.n);
  X509 *x = certificate(cert);
  EVP_PKEY *key = private_key(priv);
  BIO *buf = BIO_new(BIO_s_mem());
  int ok = cms && key && x && buf &&
           CMS_decrypt(cms, key, x, NULL, buf, CMS_BINARY) &&
           copy_bio(buf, out);
  BIO_free(buf);
  EVP_PKEY_free(key);
  X509_free(x);
  CMS_ContentInfo_free(cms);
  ERR_clear_error();
  return ok;
}
