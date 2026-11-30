# 🔐 WebSecurity Explorer — Cryptography in Go & Web Security

An interactive, step-by-step course on **applied cryptography in Go** and **web application security** for people heading into Cloud Security, IAM and AppSec. You learn hashing, password storage, HMAC, AES-GCM, key exchange, signatures, TLS and KMS envelope encryption, then the attacks that matter on the web (injection, XSS, CSRF/CORS, broken authentication, broken access control, SSRF) and how to defend an API in depth on AWS.

Every lesson has an **animated diagram**, a **code view** that types real Go examples with their real output, an **execution-flow log**, plain-English **analogies**, **memory hooks**, **trigger words**, a **quiz** with "why not the others" explanations, and a **challenge you solve by writing real Go** in the browser.

> Created by **Raul** ([@rmctech-ai](https://github.com/rmctech-ai)) · on the path to Cloud Security.
> 🏠 Part of **[Raul's Cloud Learning Hub](https://rmctech-ai.github.io/)** · Live course: https://rmctech-ai.github.io/WebSecurity-Explorer/
> Layout framework inspired by [Protocol Explorer](https://protocol-explorer-alpha.vercel.app/) by Dilum Sanjaya. All lessons, code and labs are my own work.

![WebSecurity Explorer](docs/screenshots/hero.png)

---

## ▶ Run it

No build step. Plain HTML/CSS/JS plus a WebAssembly Go engine.

```bash
python3 -m http.server 8000     # then open http://localhost:8000
```

GitHub Pages: **Settings → Pages → Deploy from a branch → `main` / root** → `https://rmctech-ai.github.io/WebSecurity-Explorer/`

### The Playground runs real Go, including crypto

The Playground is a Go interpreter written in Go and compiled to WebAssembly (`assets/goplay.wasm`, about 3 MB compressed; source in `engine/`). It uses Go's own parser and type checker, so compile errors read exactly like `go build`. For this course it gained the packages security code needs, with the primitives implemented by Go's real standard library:

`crypto/sha256`, `crypto/sha512`, `crypto/md5`, `crypto/hmac`, `crypto/subtle`, `crypto/rand`, `crypto/aes`, `crypto/cipher` (GCM), `crypto/ed25519`, `crypto/ecdh` (X25519), `crypto/pbkdf2`, `crypto/hkdf`, `hash`, `io`, `bytes`, `html`, `net/url`, `net/netip`, `encoding/hex`, `encoding/base64` (incl. RawURLEncoding), `encoding/json`, plus `fmt`, `strings`, `sort`, `regexp` and friends.

Network servers, `database/sql`, `html/template` and AWS CLI calls can't run in a browser; those examples are clearly marked and show output captured from the real tools.

![Playground](docs/screenshots/playground.png)

---

## 📚 Curriculum (16 lessons · 80 steps · 64 quiz questions · 16 Go challenges)

| # | Lesson | Track | Challenge (real Go) |
|---|---|---|---|
| 01 | Encoding Is Not Encryption | CRYPTO | Decode a "protected" base64 token |
| 02 | Hash Functions | CRYPTO | Verify a release checksum with SHA-256 |
| 03 | Storing Passwords | CRYPTO | PBKDF2 login check with constant-time compare |
| 04 | HMAC & Message Authentication | CRYPTO | Verify a webhook signature |
| 05 | Symmetric Encryption: AES-GCM | CRYPTO | Seal with a random nonce, never reuse it |
| 06 | Public Keys & Key Exchange | KEYS & TLS | X25519 + HKDF: both sides derive the same key |
| 07 | Digital Signatures | KEYS & TLS | Ed25519 release verification gate |
| 08 | TLS, Certificates & KMS | KEYS & TLS | KMS-style envelope encryption |
| 09 | HTTP & the Web Threat Model | WEB ATTACKS | Block an open redirect |
| 10 | SQL & Command Injection | WEB ATTACKS | Placeholders + ORDER BY allowlist |
| 11 | Cross-Site Scripting (XSS) | WEB ATTACKS | Escape output, block javascript: links |
| 12 | CSRF & CORS | WEB ATTACKS | Exact CORS origin allowlist |
| 13 | Sessions, Cookies & JWTs | AUTH & ACCESS | Verify a JWT: alg, signature, expiry |
| 14 | Broken Access Control | AUTH & ACCESS | Owner/admin authorization, deny by default |
| 15 | SSRF & the Cloud Metadata Service | CLOUD DEFENSE | Block metadata, private and loopback targets |
| 16 | Capstone: Defending an API | CLOUD DEFENSE | Gatekeeper: 405 → 413 → 401 → 429 → 200 |

## 🎯 Study plan (about 25 hours/week)

- **Week 1:** Lessons 1–8 (cryptography in Go). Run every example, change it, break it, and solve each challenge without the hint.
- **Week 2:** Lessons 9–16 (web security). For each attack, write down where it could appear in your own n8n/GHL/API work and how you'd test it.

**Portfolio idea:** a small Go API on ECS or Lambda with HMAC-verified webhooks, AES-GCM field encryption using KMS data keys, owner-scoped authorization, security headers, an SSRF-safe outbound client and AWS WAF in front, with a README that explains each control.

---

## ✅ Every example is verified

`tools/verify.js` runs every runnable example and every challenge solution through the **real Go toolchain** and the **browser interpreter**, and fails if outputs differ; it also checks that each starter compiles and does not already pass. Outputs shown in lessons are captured from real `go run` (`js/lessons/outputs.js`).

```bash
cd engine && go build -o /tmp/goplay . && cd ..   # native build of the interpreter
node tools/verify.js                              # 56 examples + 16 challenges, real Go vs interpreter
node tools/validate.js js/lessons                 # lesson data checks
node tools/build-cheatsheet.js                    # regenerate CHEATSHEET.md
```

Rebuild the WebAssembly engine:

```bash
cd engine
GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o ../assets/goplay.wasm .
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" ../js/wasm_exec.js
./difftest.sh tests/*.go                          # differential tests vs real Go
```

## 🧠 Study tools

Cheat sheet ([CHEATSHEET.md](CHEATSHEET.md)) · spaced-repetition **Review** of missed quiz questions · **Flashcards** · XP and levels saved in your browser · dark theme by default with a light toggle.

**Keyboard:** `→` / `←` steps · `Space` play · `Ctrl+K` search · `Ctrl+Enter` run in the Playground.

## Sources & further reading

- Go standard library crypto docs: https://pkg.go.dev/crypto
- OWASP Top 10 (2021) and API Security Top 10 (2023): https://owasp.org/Top10/ · https://owasp.org/API-Security/
- OWASP Cheat Sheet Series (Password Storage, CSRF, XSS, SSRF): https://cheatsheetseries.owasp.org/
- AWS: KMS concepts, IMDSv2, AWS WAF managed rules, ACM

## License
MIT © 2026 Raul (rmctech-ai)
