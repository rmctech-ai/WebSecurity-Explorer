# WebSecurity Cheat Sheet

_Auto-generated from the WebSecurity Explorer lessons. One master memory hook + the key commands per lesson._

## 01 · Encoding Is Not Encryption

> ★ "Encoding = costume. Encryption = locked safe."

| Command | What it does |
|---|---|
| `[]byte("text") / string(b)` | text ⇄ bytes |
| `hex.EncodeToString(b)` | bytes → hex |
| `base64.StdEncoding.EncodeToString(b)` | bytes → base64 |
| `base64.RawURLEncoding` | URL-safe, no padding (JWT) |
| `DecodeString(s)` | reverse it: no key needed |
| `a ^ b` | XOR |

**Memory hooks:**

- **Everything is bytes**: Crypto in, crypto out: []byte.
- **Hex and base64**: Hex = 2 chars/byte. Base64 = 4 chars/3 bytes.
- **Anyone can decode**: No key → no secrecy.
- **XOR: the atom of ciphers**: Encrypt and decrypt are the same XOR.
- **The goals: CIA + authenticity**: Hash · MAC · Encrypt · Sign: know which you need.

## 02 · Hash Functions

> ★ "Same input, same fingerprint. One-bit change, totally different fingerprint."

| Command | What it does |
|---|---|
| `sha256.Sum256(b)` | [32]byte digest |
| `fmt.Printf("%x", sum)` | print as hex |
| `h := sha256.New(); h.Write(b); h.Sum(nil)` | streaming |
| `sha512.Sum512(b)` | 64-byte digest |
| `sha256sum file` | CLI checksum |
| `MD5 / SHA-1` | broken: avoid |

**Memory hooks:**

- **SHA-256 in Go**: Any size in → 32 bytes out.
- **The avalanche effect**: Tiny change → unrecognisable hash.
- **Streaming with hash.Hash**: New → Write… → Sum(nil).
- **Verifying downloads and images**: Recompute → compare → refuse on mismatch.
- **Broken hashes and wrong uses**: MD5/SHA-1: retired. Fast hashes: not for passwords.

## 03 · Storing Passwords

> ★ "Salt it, slow it, compare it in constant time."

| Command | What it does |
|---|---|
| `rand.Read(salt)` | 16+ random bytes (crypto/rand) |
| `pbkdf2.Key(sha256.New, pw, salt, 600_000, 32)` | slow KDF (Go 1.24) |
| `argon2.IDKey(...)` | x/crypto/argon2: first choice |
| `bcrypt.GenerateFromPassword(pw, 12)` | x/crypto/bcrypt |
| `subtle.ConstantTimeCompare(a, b) == 1` | timing-safe equal |
| `algo$cost$salt$hash` | store parameters |

**Memory hooks:**

- **Why a fast hash fails**: Fast is good for files, terrible for passwords.
- **Salt**: Salt: random, per user, stored in the clear.
- **Slow it down: PBKDF2**: PBKDF2 600k · bcrypt cost 12 · Argon2id.
- **Verify in constant time**: Secrets are compared with subtle, never ==.
- **Store parameters, plan upgrades**: Store algo + cost + salt + hash.

## 04 · HMAC & Message Authentication

> ★ "Hash + secret key = proof the message is untouched AND from a key holder."

| Command | What it does |
|---|---|
| `hmac.New(sha256.New, key)` | keyed hash |
| `mac.Write(body); mac.Sum(nil)` | compute tag |
| `hmac.Equal(a, b)` | constant-time compare |
| `sign(timestamp + "." + body)` | replay protection |
| `X-Hub-Signature-256: sha256=…` | GitHub webhooks |
| `AWS4-HMAC-SHA256` | SigV4 |

**Memory hooks:**

- **Why plain hashes fail**: No secret, no authenticity.
- **hmac.New in Go**: hmac.New(sha256.New, key) → Write → Sum(nil).
- **Verifying a webhook**: Raw body → HMAC → hmac.Equal → else 401.
- **Replay attacks**: Sign the timestamp; reject old or repeated.
- **AWS SigV4 is HMAC all the way down**: SigV4 = chained HMACs; the secret never leaves.

## 05 · Symmetric Encryption: AES-GCM

> ★ "AES-256-GCM: one key, a fresh nonce every time, and Open() tells you if anyone touched it."

| Command | What it does |
|---|---|
| `aes.NewCipher(key32)` | AES-256 block |
| `cipher.NewGCM(block)` | AEAD mode |
| `nonce := make([]byte, gcm.NonceSize()); rand.Read(nonce)` | fresh nonce |
| `gcm.Seal(nonce, nonce, pt, aad)` | encrypt, prepend nonce |
| `gcm.Open(nil, nonce, ct, aad)` | verify + decrypt |
| `never ECB · never reuse a nonce` | the two fatal bugs |

**Memory hooks:**

- **AES is a block cipher**: Key: 16/24/32 bytes. Block: 16 bytes.
- **Why ECB mode is broken**: ECB leaks patterns. Use GCM.
- **GCM: authenticated encryption**: Seal = encrypt + tag. Open = verify + decrypt.
- **Tampering is detected**: Open error = attack. Reject it.
- **Nonces and keys in practice**: nonce := random(12); out := nonce ‖ Seal(...).

## 06 · Public Keys & Key Exchange

> ★ "My private + your public = your private + my public."

| Command | What it does |
|---|---|
| `ecdh.X25519().GenerateKey(rand.Reader)` | key pair |
| `priv.PublicKey().Bytes()` | 32-byte public key to send |
| `priv.ECDH(theirPub)` | shared secret |
| `hkdf.Key(sha256.New, secret, salt, "label", 32)` | derive keys (Go 1.24) |
| `ephemeral keys` | forward secrecy |
| `ssh-keygen -t ed25519` | SSH key pair |

**Memory hooks:**

- **The key distribution problem**: Symmetric is fast; asymmetric solves key sharing.
- **X25519 Diffie-Hellman**: ECDH(myPriv, yourPub) == ECDH(yourPriv, myPub).
- **Deterministic keys for testing**: Fixed keys in tests only.
- **HKDF: secret → keys**: DH secret → HKDF(label) → AES key.
- **Forward secrecy and the MITM problem**: Ephemeral = forward secrecy. Signatures stop MITM.

## 07 · Digital Signatures

> ★ "Private key signs. Public key verifies. Nobody else can sign."

| Command | What it does |
|---|---|
| `ed25519.GenerateKey(rand.Reader)` | pub, priv |
| `ed25519.Sign(priv, msg)` | 64-byte signature |
| `ed25519.Verify(pub, msg, sig)` | bool |
| `priv.Public().(ed25519.PublicKey)` | get public key |
| `JWT = header.payload.sig (base64url)` | readable, signed |
| `pin alg; reject "none"` | JWT rule |

**Memory hooks:**

- **Sign and verify**: Sign(priv, msg) → Verify(pub, msg, sig).
- **Any change breaks it**: Signed ≠ secret.
- **HMAC vs signatures**: Two trusted parties → HMAC. Many verifiers → signature.
- **JWTs and the alg header**: JWT payloads are public. Pin the alg.
- **Signing release manifests**: Hash the artifact, sign the hash, verify before deploy.

## 08 · TLS, Certificates & KMS

> ★ "TLS = key exchange + certificate + AEAD. KMS = keys that never leave the HSM."

| Command | What it does |
|---|---|
| `openssl s_client -connect host:443` | inspect TLS + cert |
| `openssl x509 -noout -dates` | expiry |
| `aws acm request-certificate --validation-method DNS` | free auto-renewing cert |
| `Strict-Transport-Security: max-age=31536000` | HSTS |
| `kms generate-data-key / decrypt` | envelope encryption |
| `encryption context` | KMS AAD |

**Memory hooks:**

- **Certificates and chains of trust**: Leaf → intermediate → trusted root.
- **The TLS 1.3 handshake**: Hello · key share · certificate · signature · encrypted.
- **TLS on AWS**: ACM cert · TLS 1.3 policy · HTTPS redirect · HSTS.
- **KMS envelope encryption**: Data key encrypts data. KMS key encrypts data key.
- **Key management rules**: Key policy · rotation · encryption context · CloudTrail.

## 09 · HTTP & the Web Threat Model

> ★ "All input is hostile until proven otherwise."

| Command | What it does |
|---|---|
| `url.Parse(raw)` | never slice URLs by hand |
| `u.Query().Get("id")` | read query params |
| `origin = scheme + host + port` | SOP |
| `regexp.MustCompile(`^[0-9]+$`)` | allowlist shape |
| `STRIDE` | threat categories |
| `next must start with "/" not "//"` | no open redirect |

**Memory hooks:**

- **Anatomy of a request**: Client-side checks are UX, not security.
- **Same-origin policy**: Origin = scheme + host + port.
- **OWASP Top 10 (2021)**: Access control · crypto · injection · misconfig · SSRF.
- **Threat modelling with STRIDE**: STRIDE each box and arrow.
- **Allowlist, don't blocklist**: Define good; reject everything else.

## 10 · SQL & Command Injection

> ★ "Placeholders, not plus signs."

| Command | What it does |
|---|---|
| `db.QueryContext(ctx, "… = $1", v)` | parameterized (Postgres) |
| `"… = ?"` | MySQL / SQLite placeholder |
| `map[string]string{"date": "created_at"}` | identifier allowlist |
| `exec.Command("ping", "-c", "1", host)` | no shell |
| `gosec ./...` | find string-built SQL |
| `AWSManagedRulesSQLiRuleSet` | WAF SQLi rules |

**Memory hooks:**

- **How SQL injection works**: A quote in the input ends your string.
- **Parameterized queries**: $1 / ? placeholders; values passed separately.
- **What can't be a parameter**: Identifiers: map[string]string allowlist.
- **Command injection**: exec.Command(prog, args...) — no sh -c.
- **Defence in depth**: Params · least-privilege DB user · WAF · gosec.

## 11 · Cross-Site Scripting (XSS)

> ★ "Escape on output, for the right context."

| Command | What it does |
|---|---|
| `html.EscapeString(s)` | HTML text/attribute |
| `html/template` | contextual auto-escape |
| `url.Parse → scheme in {http, https}` | safe links |
| `el.textContent = s` | client-side safe write |
| `Content-Security-Policy: script-src 'self'` | CSP |
| `Set-Cookie: …; HttpOnly` | JS cannot read cookie |

**Memory hooks:**

- **Stored XSS**: Your page + their script = their control.
- **Escape for HTML**: <script> is text, not a tag.
- **Context matters: html/template**: html/template, never text/template, for HTML.
- **Dangerous URLs**: Allowlist URL schemes.
- **Content Security Policy**: CSP + HttpOnly = XSS damage control.

## 12 · CSRF & CORS

> ★ "CSRF: block forged writes. CORS: allowlist exact origins."

| Command | What it does |
|---|---|
| `Set-Cookie: s=…; Secure; HttpOnly; SameSite=Lax` | session cookie |
| `token = HMAC(key, "csrf:"+session)` | stateless CSRF token |
| `check Origin / Sec-Fetch-Site on POST` | header defence |
| `Access-Control-Allow-Origin: <exact>` | CORS |
| `allowed[origin] (map)` | exact allowlist |
| `never * with credentials` | CORS rule |

**Memory hooks:**

- **How CSRF works**: Cookies ride along on cross-site requests.
- **SameSite cookies**: Session cookie: Secure; HttpOnly; SameSite=Lax.
- **CSRF tokens with HMAC**: token = HMAC(key, session) · check Origin.
- **CORS: what it really does**: CORS controls reading, not sending.
- **CORS mistakes**: Exact match from a set. No suffixes, no null.

## 13 · Sessions, Cookies & JWTs

> ★ "Random session IDs; JWTs: alg pinned, signature first, then claims."

| Command | What it does |
|---|---|
| `rand.Read(b) / rand.Text()` | session IDs |
| `Set-Cookie: …; Secure; HttpOnly; SameSite=Lax` | cookie flags |
| `b64url(header).b64url(payload).sig` | JWT layout |
| `pin alg; reject "none"` | verify step 1 |
| `hmac.Equal(sig, expected)` | verify step 2 |
| `now < exp · iss · aud` | verify step 3 |

**Memory hooks:**

- **Session IDs**: crypto/rand · rotate on login · expire.
- **Anatomy of an HS256 JWT**: sig = HMAC(key, b64(header) + "." + b64(payload)).
- **Verifying correctly**: Pin alg → verify sig → check exp/iss/aud.
- **Where to keep tokens**: HttpOnly cookie · short expiry · rotate refresh tokens.
- **MFA, passkeys and managed identity**: MFA everywhere; passkeys best; use an IdP.

## 14 · Broken Access Control

> ★ "Logged in ≠ allowed. Check the object, every time, default deny."

| Command | What it does |
|---|---|
| `WHERE id = $1 AND owner_id = $2` | scoped query |
| `return 404 for others' objects` | don't confirm existence |
| `perms[role][action]` | deny by default |
| `decode into ProfileUpdate{Name}` | no mass assignment |
| `role × endpoint test matrix` | authz tests |
| `Cedar / Verified Permissions` | policy engine |

**Memory hooks:**

- **IDOR / BOLA**: Authenticated ≠ authorized for this object.
- **Check ownership on every object**: Query by (id AND owner). 404 for others.
- **Roles and permissions**: permission lookup; missing = deny.
- **Mass assignment**: Decode into an input struct, not the model.
- **Test and log authorization**: Role × endpoint test matrix + denial logs.

## 15 · SSRF & the Cloud Metadata Service

> ★ "Never let users choose where your server connects."

| Command | What it does |
|---|---|
| `--http-tokens required --http-put-response-hop-limit 1` | IMDSv2 |
| `url.Parse → Scheme == "https"` | scheme allowlist |
| `netip.ParseAddr(h).Unmap()` | normalise IP |
| `IsPrivate / IsLoopback / IsLinkLocalUnicast` | block internal |
| `net.Dialer{Control: …}` | check at dial time |
| `CheckRedirect → ErrUseLastResponse` | no blind redirects |

**Memory hooks:**

- **The attack**: Your server's network position becomes the attacker's.
- **IMDSv2 and hop limits**: HttpTokens=required · hop limit 1.
- **Validate the destination**: https only · no private/loopback/link-local.
- **DNS rebinding and redirects**: Validate at dial time; no blind redirects.
- **Network-level defences**: Isolate fetchers · restrict egress · GuardDuty.

## 16 · Capstone: Defending an API

> ★ "Cheap checks first, identity next, then business logic, and log every decision."

| Command | What it does |
|---|---|
| `Strict-Transport-Security / CSP / nosniff` | headers |
| `http.MaxBytesReader(w, r.Body, 1<<20)` | 413 on big bodies |
| `ReadHeaderTimeout: 5 * time.Second` | slowloris defence |
| `token bucket → 429 + Retry-After` | rate limit |
| `slog + redact secrets` | safe logs |
| `WAF managed rules + rate-based rule` | edge defence |

**Memory hooks:**

- **Security headers**: HSTS · CSP · nosniff · Referrer-Policy · frame-ancestors.
- **Limits and timeouts**: MaxBytesReader · server timeouts · page-size caps.
- **Rate limiting**: Bucket empty → 429 + Retry-After.
- **Logging without leaking**: Log decisions, redact secrets, alert on spikes.
- **The edge on AWS**: CloudFront · WAF managed rules · rate rule · Shield.

