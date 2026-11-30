package main

// Crypto, encoding and web-security packages for the playground (used by WebSecurity Explorer).
// Pure-Go logic lives in these stubs; primitives (AES, GCM, SHA-2, Ed25519, X25519, PBKDF2, HKDF,
// URL/IP parsing, HTML escaping) are implemented natively with the real Go standard library.

func init() {
	for k, v := range cryptoStubs {
		stubSrc[k] = v
	}
	delete(unsupportedPkgs, "io")
	stubSrc["crypto/sha256"] = `package sha256
import "hash"
const Size = 32
const BlockSize = 64
func Sum256(data []byte) [Size]byte
type digest struct{ buf []byte }
func New() hash.Hash { return &digest{} }
func (d *digest) Write(p []byte) (int, error) { d.buf = append(d.buf, p...); return len(p), nil }
func (d *digest) Sum(b []byte) []byte { s := Sum256(d.buf); return append(b, s[:]...) }
func (d *digest) Reset() { d.buf = nil }
func (d *digest) Size() int { return Size }
func (d *digest) BlockSize() int { return BlockSize }
`
	stubSrc["encoding/base64"] = `package base64
type Encoding struct{ url bool; raw bool }
var StdEncoding = &Encoding{false, false}
var URLEncoding = &Encoding{true, false}
var RawStdEncoding = &Encoding{false, true}
var RawURLEncoding = &Encoding{true, true}
func (e *Encoding) EncodeToString(src []byte) string
func (e *Encoding) DecodeString(s string) ([]byte, error)
`
}

var cryptoStubs = map[string]string{
	"io": `package io
import "errors"
type Reader interface{ Read(p []byte) (n int, err error) }
type Writer interface{ Write(p []byte) (n int, err error) }
var EOF = errors.New("EOF")
var ErrUnexpectedEOF = errors.New("unexpected EOF")
func ReadFull(r Reader, buf []byte) (n int, err error) {
	for n < len(buf) && err == nil {
		var nn int
		nn, err = r.Read(buf[n:])
		n += nn
	}
	if n >= len(buf) {
		err = nil
	} else if n > 0 && err == EOF {
		err = ErrUnexpectedEOF
	}
	return
}
`,
	"hash": `package hash
type Hash interface {
	Write(p []byte) (n int, err error)
	Sum(b []byte) []byte
	Reset()
	Size() int
	BlockSize() int
}
`,
	"crypto": `package crypto
type PublicKey any
type PrivateKey any
`,
	"bytes": `package bytes
func Equal(a, b []byte) bool { return string(a) == string(b) }
func Compare(a, b []byte) int {
	sa, sb := string(a), string(b)
	if sa < sb {
		return -1
	}
	if sa > sb {
		return 1
	}
	return 0
}
func HasPrefix(s, prefix []byte) bool { return len(s) >= len(prefix) && string(s[:len(prefix)]) == string(prefix) }
func Repeat(b []byte, count int) []byte {
	out := make([]byte, 0, len(b)*count)
	for i := 0; i < count; i++ {
		out = append(out, b...)
	}
	return out
}
func Contains(b, sub []byte) bool { return containsStr(string(b), string(sub)) }
func containsStr(s, sub string) bool
`,
	"crypto/sha512": `package sha512
import "hash"
const Size = 64
const BlockSize = 128
func Sum512(data []byte) [Size]byte
type digest struct{ buf []byte }
func New() hash.Hash { return &digest{} }
func (d *digest) Write(p []byte) (int, error) { d.buf = append(d.buf, p...); return len(p), nil }
func (d *digest) Sum(b []byte) []byte { s := Sum512(d.buf); return append(b, s[:]...) }
func (d *digest) Reset() { d.buf = nil }
func (d *digest) Size() int { return Size }
func (d *digest) BlockSize() int { return BlockSize }
`,
	"crypto/hmac": `package hmac
import "hash"
type hm struct {
	inner, outer hash.Hash
	ipad, opad   []byte
}
func New(h func() hash.Hash, key []byte) hash.Hash {
	inner, outer := h(), h()
	bs := inner.BlockSize()
	if len(key) > bs {
		outer.Write(key)
		key = outer.Sum(nil)
		outer.Reset()
	}
	ipad := make([]byte, bs)
	opad := make([]byte, bs)
	copy(ipad, key)
	copy(opad, key)
	for i := range ipad {
		ipad[i] ^= 0x36
		opad[i] ^= 0x5c
	}
	inner.Write(ipad)
	return &hm{inner, outer, ipad, opad}
}
func (m *hm) Write(p []byte) (int, error) { return m.inner.Write(p) }
func (m *hm) Sum(b []byte) []byte {
	in := m.inner.Sum(nil)
	m.outer.Reset()
	m.outer.Write(m.opad)
	m.outer.Write(in)
	return m.outer.Sum(b)
}
func (m *hm) Reset()         { m.inner.Reset(); m.inner.Write(m.ipad) }
func (m *hm) Size() int      { return m.outer.Size() }
func (m *hm) BlockSize() int { return m.inner.BlockSize() }
func Equal(mac1, mac2 []byte) bool
`,
	"crypto/subtle": `package subtle
func ConstantTimeCompare(x, y []byte) int
`,
	"crypto/rand": `package rand
import "io"
type reader struct{}
func (r *reader) Read(b []byte) (int, error) { fill(b); return len(b), nil }
var Reader io.Reader = &reader{}
func fill(b []byte)
func Read(b []byte) (n int, err error) { fill(b); return len(b), nil }
func Text() string
`,
	"crypto/aes": `package aes
import "crypto/cipher"
const BlockSize = 16
type KeySizeError int
func (k KeySizeError) Error() string { return "crypto/aes: invalid key size " + itoa(int(k)) }
func itoa(n int) string
type aesCipher struct{ key []byte }
func NewCipher(key []byte) (cipher.Block, error) {
	switch len(key) {
	case 16, 24, 32:
	default:
		return nil, KeySizeError(len(key))
	}
	k := make([]byte, len(key))
	copy(k, key)
	return &aesCipher{k}, nil
}
func (c *aesCipher) BlockSize() int { return BlockSize }
func (c *aesCipher) Encrypt(dst, src []byte) {
	if len(src) < BlockSize {
		panic("crypto/aes: input not full block")
	}
	copy(dst, encryptBlock(c.key, src[:BlockSize]))
}
func (c *aesCipher) Decrypt(dst, src []byte) {
	if len(src) < BlockSize {
		panic("crypto/aes: input not full block")
	}
	copy(dst, decryptBlock(c.key, src[:BlockSize]))
}
func (c *aesCipher) RawKey() []byte { return c.key }
func encryptBlock(key, src []byte) []byte
func decryptBlock(key, src []byte) []byte
`,
	"crypto/cipher": `package cipher
import "errors"
type Block interface {
	BlockSize() int
	Encrypt(dst, src []byte)
	Decrypt(dst, src []byte)
}
type AEAD interface {
	NonceSize() int
	Overhead() int
	Seal(dst, nonce, plaintext, additionalData []byte) []byte
	Open(dst, nonce, ciphertext, additionalData []byte) ([]byte, error)
}
type gcm struct{ key []byte }
var errOpen = errors.New("cipher: message authentication failed")
func NewGCM(b Block) (AEAD, error) {
	k, ok := b.(interface{ RawKey() []byte })
	if !ok || b.BlockSize() != 16 {
		return nil, errors.New("cipher: NewGCM requires 128-bit block cipher")
	}
	return &gcm{k.RawKey()}, nil
}
func (g *gcm) NonceSize() int { return 12 }
func (g *gcm) Overhead() int  { return 16 }
func (g *gcm) Seal(dst, nonce, plaintext, additionalData []byte) []byte {
	if len(nonce) != 12 {
		panic("crypto/cipher: incorrect nonce length given to GCM")
	}
	return append(dst, gcmSeal(g.key, nonce, plaintext, additionalData)...)
}
func (g *gcm) Open(dst, nonce, ciphertext, additionalData []byte) ([]byte, error) {
	if len(nonce) != 12 {
		panic("crypto/cipher: incorrect nonce length given to GCM")
	}
	pt, ok := gcmOpen(g.key, nonce, ciphertext, additionalData)
	if !ok {
		return nil, errOpen
	}
	return append(dst, pt...), nil
}
func gcmSeal(key, nonce, plaintext, ad []byte) []byte
func gcmOpen(key, nonce, ciphertext, ad []byte) ([]byte, bool)
`,
	"crypto/ed25519": `package ed25519
import (
	"crypto"
	"io"
)
const (
	PublicKeySize  = 32
	PrivateKeySize = 64
	SignatureSize  = 64
	SeedSize       = 32
)
type PublicKey []byte
type PrivateKey []byte
func (priv PrivateKey) Public() crypto.PublicKey {
	pub := make([]byte, PublicKeySize)
	copy(pub, priv[32:])
	return PublicKey(pub)
}
func (priv PrivateKey) Seed() []byte {
	s := make([]byte, SeedSize)
	copy(s, priv[:32])
	return s
}
func (pub PublicKey) Equal(x crypto.PublicKey) bool {
	o, ok := x.(PublicKey)
	return ok && string(o) == string(pub)
}
func GenerateKey(rand io.Reader) (PublicKey, PrivateKey, error) {
	seed := make([]byte, SeedSize)
	if rand == nil {
		randomSeed(seed)
	} else if _, err := io.ReadFull(rand, seed); err != nil {
		return nil, nil, err
	}
	priv := NewKeyFromSeed(seed)
	return PublicKey(priv[32:]), priv, nil
}
func NewKeyFromSeed(seed []byte) PrivateKey {
	if len(seed) != SeedSize {
		panic("ed25519: bad seed length: " + itoa(len(seed)))
	}
	return PrivateKey(fromSeed(seed))
}
func Sign(privateKey PrivateKey, message []byte) []byte {
	if len(privateKey) != PrivateKeySize {
		panic("ed25519: bad private key length: " + itoa(len(privateKey)))
	}
	return sign(privateKey, message)
}
func Verify(publicKey PublicKey, message, sig []byte) bool {
	if len(publicKey) != PublicKeySize {
		panic("ed25519: bad public key length: " + itoa(len(publicKey)))
	}
	return verify(publicKey, message, sig)
}
func randomSeed(b []byte)
func fromSeed(seed []byte) []byte
func sign(priv, msg []byte) []byte
func verify(pub, msg, sig []byte) bool
func itoa(n int) string
`,
	"crypto/ecdh": `package ecdh
import (
	"errors"
	"io"
)
type Curve interface {
	GenerateKey(rand io.Reader) (*PrivateKey, error)
	NewPrivateKey(key []byte) (*PrivateKey, error)
	NewPublicKey(key []byte) (*PublicKey, error)
}
type PublicKey struct{ b []byte }
type PrivateKey struct{ b []byte; pub *PublicKey }
type x25519 struct{}
func X25519() Curve { return x25519{} }
func (x25519) GenerateKey(rand io.Reader) (*PrivateKey, error) {
	k := make([]byte, 32)
	if _, err := io.ReadFull(rand, k); err != nil {
		return nil, err
	}
	return x25519{}.NewPrivateKey(k)
}
func (x25519) NewPrivateKey(key []byte) (*PrivateKey, error) {
	if len(key) != 32 {
		return nil, errors.New("crypto/ecdh: invalid private key size")
	}
	k := make([]byte, 32)
	copy(k, key)
	return &PrivateKey{k, &PublicKey{pubFrom(k)}}, nil
}
func (x25519) NewPublicKey(key []byte) (*PublicKey, error) {
	if len(key) != 32 {
		return nil, errors.New("crypto/ecdh: invalid public key")
	}
	k := make([]byte, 32)
	copy(k, key)
	return &PublicKey{k}, nil
}
func (k *PrivateKey) PublicKey() *PublicKey { return k.pub }
func (k *PrivateKey) Bytes() []byte          { out := make([]byte, 32); copy(out, k.b); return out }
func (k *PublicKey) Bytes() []byte           { out := make([]byte, 32); copy(out, k.b); return out }
func (k *PublicKey) Equal(x *PublicKey) bool { return string(k.b) == string(x.b) }
func (k *PrivateKey) ECDH(remote *PublicKey) ([]byte, error) {
	s, ok := shared(k.b, remote.b)
	if !ok {
		return nil, errors.New("crypto/ecdh: bad X25519 remote ECDH input: low order point")
	}
	return s, nil
}
func pubFrom(priv []byte) []byte
func shared(priv, pub []byte) ([]byte, bool)
`,
	"crypto/pbkdf2": `package pbkdf2
import "hash"
func Key(h func() hash.Hash, password string, salt []byte, iter, keyLength int) ([]byte, error) {
	return key(h().Size(), password, salt, iter, keyLength), nil
}
func key(size int, password string, salt []byte, iter, keyLength int) []byte
`,
	"crypto/hkdf": `package hkdf
import "hash"
func Key(h func() hash.Hash, secret, salt []byte, info string, keyLength int) ([]byte, error) {
	return key(h().Size(), secret, salt, info, keyLength), nil
}
func key(size int, secret, salt []byte, info string, keyLength int) []byte
`,
	"html": `package html
func EscapeString(s string) string
func UnescapeString(s string) string
`,
	"net/url": `package url
import "errors"
type Values map[string][]string
func (v Values) Get(key string) string {
	vs := v[key]
	if len(vs) == 0 {
		return ""
	}
	return vs[0]
}
func (v Values) Set(key, value string) { v[key] = []string{value} }
func (v Values) Add(key, value string) { v[key] = append(v[key], value) }
func (v Values) Has(key string) bool   { _, ok := v[key]; return ok }
func (v Values) Encode() string        { return encodeValues(v) }
type Userinfo struct{ raw string }
func (u *Userinfo) Username() string { n, _, _ := userParts(u.raw); return n }
func (u *Userinfo) Password() (string, bool) { _, p, ok := userParts(u.raw); return p, ok }
func (u *Userinfo) String() string { return u.raw }
func userParts(raw string) (string, string, bool)
type URL struct {
	Scheme   string
	Opaque   string
	User     *Userinfo
	Host     string
	Path     string
	RawQuery string
	Fragment string
}
func Parse(rawURL string) (*URL, error) {
	f, ok, msg := parse(rawURL)
	if !ok {
		return nil, errors.New(msg)
	}
	u := &URL{Scheme: f[0], Opaque: f[1], Host: f[3], Path: f[4], RawQuery: f[5], Fragment: f[6]}
	if f[7] == "1" {
		u.User = &Userinfo{f[2]}
	}
	return u, nil
}
func (u *URL) Hostname() string { h, _ := splitHost(u.Host); return h }
func (u *URL) Port() string     { _, p := splitHost(u.Host); return p }
func (u *URL) Query() Values    { v, _ := ParseQuery(u.RawQuery); return v }
func (u *URL) IsAbs() bool      { return u.Scheme != "" }
func (u *URL) String() string {
	user := ""
	if u.User != nil {
		user = u.User.raw
	}
	return build(u.Scheme, u.Opaque, user, u.User != nil, u.Host, u.Path, u.RawQuery, u.Fragment)
}
func ParseQuery(query string) (Values, error) {
	ks, vs := parseQuery(query)
	m := Values{}
	for i := range ks {
		m[ks[i]] = append(m[ks[i]], vs[i])
	}
	return m, nil
}
func QueryEscape(s string) string
func PathEscape(s string) string
func QueryUnescape(s string) (string, error) {
	r, ok := unescape(s)
	if !ok {
		return "", errors.New("invalid URL escape")
	}
	return r, nil
}
func parse(raw string) ([8]string, bool, string)
func splitHost(h string) (string, string)
func build(scheme, opaque, user string, hasUser bool, host, path, query, frag string) string
func parseQuery(q string) ([]string, []string)
func encodeValues(v map[string][]string) string
func unescape(s string) (string, bool)
`,
	"net/netip": `package netip
import "errors"
type Addr struct{ s string }
func ParseAddr(s string) (Addr, error) {
	c, ok := canon(s)
	if !ok {
		return Addr{}, errors.New("ParseAddr(" + quote(s) + "): unable to parse IP")
	}
	return Addr{c}, nil
}
func MustParseAddr(s string) Addr {
	a, err := ParseAddr(s)
	if err != nil {
		panic(err)
	}
	return a
}
func (a Addr) String() string { if a.s == "" { return "invalid IP" }; return a.s }
func (a Addr) IsValid() bool             { return a.s != "" }
func (a Addr) Is4() bool                 { return flag(a.s, "4") }
func (a Addr) Is6() bool                 { return flag(a.s, "6") }
func (a Addr) IsLoopback() bool          { return flag(a.s, "loopback") }
func (a Addr) IsPrivate() bool           { return flag(a.s, "private") }
func (a Addr) IsLinkLocalUnicast() bool  { return flag(a.s, "linklocal") }
func (a Addr) IsUnspecified() bool       { return flag(a.s, "unspecified") }
func (a Addr) IsGlobalUnicast() bool     { return flag(a.s, "global") }
func (a Addr) IsMulticast() bool         { return flag(a.s, "multicast") }
func (a Addr) Unmap() Addr               { return Addr{unmap(a.s)} }
type Prefix struct{ s string }
func ParsePrefix(s string) (Prefix, error) {
	c, ok := canonPrefix(s)
	if !ok {
		return Prefix{}, errors.New("netip.ParsePrefix(" + quote(s) + "): bad prefix")
	}
	return Prefix{c}, nil
}
func MustParsePrefix(s string) Prefix {
	p, err := ParsePrefix(s)
	if err != nil {
		panic(err)
	}
	return p
}
func (p Prefix) Contains(a Addr) bool { return contains(p.s, a.s) }
func (p Prefix) String() string       { return p.s }
func canon(s string) (string, bool)
func canonPrefix(s string) (string, bool)
func flag(s, which string) bool
func unmap(s string) string
func contains(p, a string) bool
func quote(s string) string
`,
}
