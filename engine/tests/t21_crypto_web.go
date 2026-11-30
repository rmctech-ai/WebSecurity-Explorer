package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"html"
	"net/netip"
	"net/url"
)

func main() {
	h := sha256.New()
	h.Write([]byte("hello "))
	h.Write([]byte("world"))
	fmt.Printf("%x\n", h.Sum(nil))
	fmt.Printf("%x\n", sha256.Sum256([]byte("hello world")))
	s5 := sha512.Sum512([]byte("abc"))
	fmt.Println(hex.EncodeToString(s5[:8]))
	mac := hmac.New(sha256.New, []byte("secret-key"))
	mac.Write([]byte("amount=100&to=raul"))
	sig := mac.Sum(nil)
	fmt.Println(hex.EncodeToString(sig))
	long := hmac.New(sha256.New, bytes.Repeat([]byte("k"), 100))
	long.Write([]byte("x"))
	fmt.Printf("%x\n", long.Sum(nil))
	fmt.Println(hmac.Equal(sig, sig), subtle.ConstantTimeCompare([]byte("a"), []byte("b")))
	key := []byte("0123456789abcdef0123456789abcdef")
	blk, err := aes.NewCipher(key)
	fmt.Println(err)
	gcm, _ := cipher.NewGCM(blk)
	nonce := make([]byte, gcm.NonceSize())
	ct := gcm.Seal(nil, nonce, []byte("card=4111"), []byte("user:42"))
	fmt.Println(hex.EncodeToString(ct), len(ct), gcm.Overhead())
	pt, err := gcm.Open(nil, nonce, ct, []byte("user:42"))
	fmt.Println(string(pt), err)
	ct[0] ^= 1
	_, err = gcm.Open(nil, nonce, ct, []byte("user:42"))
	fmt.Println(err)
	_, err = aes.NewCipher([]byte("short"))
	fmt.Println(err)
	out := make([]byte, 16)
	blk.Encrypt(out, []byte("YELLOW SUBMARINE"))
	fmt.Printf("%x\n", out)
	seed := bytes.Repeat([]byte{7}, 32)
	priv := ed25519.NewKeyFromSeed(seed)
	pub := priv.Public().(ed25519.PublicKey)
	sg := ed25519.Sign(priv, []byte("deploy v1.4.2"))
	fmt.Println(hex.EncodeToString(pub), len(sg), ed25519.Verify(pub, []byte("deploy v1.4.2"), sg), ed25519.Verify(pub, []byte("deploy v9"), sg))
	p2, k2, _ := ed25519.GenerateKey(rand.Reader)
	fmt.Println(len(p2), len(k2))
	a, _ := ecdh.X25519().NewPrivateKey(bytes.Repeat([]byte{1}, 32))
	b, _ := ecdh.X25519().NewPrivateKey(bytes.Repeat([]byte{2}, 32))
	s1, _ := a.ECDH(b.PublicKey())
	s2, _ := b.ECDH(a.PublicKey())
	fmt.Println(hex.EncodeToString(s1)[:16], bytes.Equal(s1, s2))
	c, _ := ecdh.X25519().GenerateKey(rand.Reader)
	fmt.Println(len(c.PublicKey().Bytes()))
	dk, _ := pbkdf2.Key(sha256.New, "hunter2", []byte("salty"), 1000, 32)
	fmt.Println(hex.EncodeToString(dk))
	hk, _ := hkdf.Key(sha256.New, []byte("shared"), nil, "aes-key", 16)
	fmt.Println(hex.EncodeToString(hk))
	r := make([]byte, 16)
	n, _ := rand.Read(r)
	fmt.Println(n, len(rand.Text()))
	fmt.Println(base64.RawURLEncoding.EncodeToString([]byte("{\"alg\":\"HS256\"}")), base64.StdEncoding.EncodeToString([]byte("hi?")))
	fmt.Println(html.EscapeString(`<script>alert("x")</script>&'`))
	u, err := url.Parse("https://raul:pw@api.example.com:8443/v1/items?id=5&id=6&q=a+b#top")
	fmt.Println(u.Scheme, u.Host, u.Hostname(), u.Port(), u.Path, u.RawQuery, u.Fragment, u.User.Username(), err)
	fmt.Println(u.Query().Get("q"), u.Query()["id"], u.String())
	_, err = url.Parse("http://[::1")
	fmt.Println(err)
	v := url.Values{}
	v.Set("next", "/home?x=1")
	v.Add("a", "1 2")
	fmt.Println(v.Encode(), url.QueryEscape("a b&c"))
	for _, s := range []string{"169.254.169.254", "10.0.1.5", "127.0.0.1", "8.8.8.8", "::1", "::ffff:127.0.0.1", "nope"} {
		ip, err := netip.ParseAddr(s)
		if err != nil {
			fmt.Println(err)
			continue
		}
		fmt.Println(ip, ip.IsPrivate(), ip.IsLoopback(), ip.IsLinkLocalUnicast(), ip.Unmap().IsLoopback())
	}
	pf := netip.MustParsePrefix("10.0.0.0/16")
	fmt.Println(pf.Contains(netip.MustParseAddr("10.0.3.4")), pf)
}
