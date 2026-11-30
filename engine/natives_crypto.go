package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"hash"
	"html"
	"net/netip"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

func fillSlice(v any, b []byte) {
	if v == nil {
		return
	}
	s := v.(*SliceVal)
	for i := 0; i < s.len && i < len(b); i++ {
		(*s.arr)[s.off+i] = uint64(b[i])
	}
}

func addCryptoNatives(n map[string]func(g *G, a []any) []any) {
	S := func(v any) string { return v.(string) }
	I := func(v any) int { return int(toInt(v)) }
	B := byteSlice
	itoa := func(g *G, a []any) []any { return one(strconv.Itoa(I(a[0]))) }
	n["crypto/aes.itoa"], n["crypto/ed25519.itoa"] = itoa, itoa
	n["bytes.containsStr"] = func(g *G, a []any) []any { return one(strings.Contains(S(a[0]), S(a[1]))) }
	toArr := func(b []byte) any {
		av := &ArrayVal{e: make([]any, len(b))}
		for i, c := range b {
			av.e[i] = uint64(c)
		}
		return av
	}
	n["crypto/sha512.Sum512"] = func(g *G, a []any) []any { s := sha512.Sum512(B(a[0])); return one(toArr(s[:])) }
	n["crypto/hmac.Equal"] = func(g *G, a []any) []any { return one(subtle.ConstantTimeCompare(B(a[0]), B(a[1])) == 1) }
	n["crypto/subtle.ConstantTimeCompare"] = func(g *G, a []any) []any { return one(int64(subtle.ConstantTimeCompare(B(a[0]), B(a[1])))) }
	n["crypto/rand.fill"] = func(g *G, a []any) []any {
		s := a[0].(*SliceVal)
		b := make([]byte, s.len)
		rand.Read(b)
		fillSlice(a[0], b)
		return nil
	}
	n["crypto/rand.Text"] = func(g *G, a []any) []any { return one(rand.Text()) }
	n["crypto/aes.encryptBlock"] = func(g *G, a []any) []any {
		c, _ := aes.NewCipher(B(a[0]))
		out := make([]byte, 16)
		c.Encrypt(out, B(a[1]))
		return one(mkByteSlice(out))
	}
	n["crypto/aes.decryptBlock"] = func(g *G, a []any) []any {
		c, _ := aes.NewCipher(B(a[0]))
		out := make([]byte, 16)
		c.Decrypt(out, B(a[1]))
		return one(mkByteSlice(out))
	}
	gcmOf := func(k []byte) cipher.AEAD { c, _ := aes.NewCipher(k); g, _ := cipher.NewGCM(c); return g }
	n["crypto/cipher.gcmSeal"] = func(g *G, a []any) []any {
		return one(mkByteSlice(gcmOf(B(a[0])).Seal(nil, B(a[1]), B(a[2]), B(a[3]))))
	}
	n["crypto/cipher.gcmOpen"] = func(g *G, a []any) []any {
		pt, err := gcmOf(B(a[0])).Open(nil, B(a[1]), B(a[2]), B(a[3]))
		if err != nil {
			return []any{nil, false}
		}
		if pt == nil {
			pt = []byte{}
		}
		return []any{mkByteSlice(pt), true}
	}
	n["crypto/ed25519.randomSeed"] = func(g *G, a []any) []any {
		b := make([]byte, 32)
		rand.Read(b)
		fillSlice(a[0], b)
		return nil
	}
	n["crypto/ed25519.fromSeed"] = func(g *G, a []any) []any { return one(mkByteSlice(ed25519.NewKeyFromSeed(B(a[0])))) }
	n["crypto/ed25519.sign"] = func(g *G, a []any) []any { return one(mkByteSlice(ed25519.Sign(B(a[0]), B(a[1])))) }
	n["crypto/ed25519.verify"] = func(g *G, a []any) []any { return one(ed25519.Verify(B(a[0]), B(a[1]), B(a[2]))) }
	n["crypto/ecdh.pubFrom"] = func(g *G, a []any) []any {
		k, err := ecdh.X25519().NewPrivateKey(B(a[0]))
		if err != nil {
			return one(mkByteSlice(make([]byte, 32)))
		}
		return one(mkByteSlice(k.PublicKey().Bytes()))
	}
	n["crypto/ecdh.shared"] = func(g *G, a []any) []any {
		k, err := ecdh.X25519().NewPrivateKey(B(a[0]))
		if err != nil {
			return []any{nil, false}
		}
		p, err := ecdh.X25519().NewPublicKey(B(a[1]))
		if err != nil {
			return []any{nil, false}
		}
		s, err := k.ECDH(p)
		if err != nil {
			return []any{nil, false}
		}
		return []any{mkByteSlice(s), true}
	}
	hf := func(size int) func() hash.Hash {
		if size == 64 {
			return sha512.New
		}
		return sha256.New
	}
	n["crypto/pbkdf2.key"] = func(g *G, a []any) []any {
		k, _ := pbkdf2.Key(hf(I(a[0])), S(a[1]), B(a[2]), I(a[3]), I(a[4]))
		return one(mkByteSlice(k))
	}
	n["crypto/hkdf.key"] = func(g *G, a []any) []any {
		k, _ := hkdf.Key(hf(I(a[0])), B(a[1]), B(a[2]), S(a[3]), I(a[4]))
		return one(mkByteSlice(k))
	}
	n["html.EscapeString"] = func(g *G, a []any) []any { return one(html.EscapeString(S(a[0]))) }
	n["html.UnescapeString"] = func(g *G, a []any) []any { return one(html.UnescapeString(S(a[0]))) }
	// net/url
	n["net/url.parse"] = func(g *G, a []any) []any {
		u, err := url.Parse(S(a[0]))
		av := &ArrayVal{e: make([]any, 8)}
		for i := range av.e {
			av.e[i] = ""
		}
		if err != nil {
			return []any{av, false, err.Error()}
		}
		av.e[0], av.e[1], av.e[3], av.e[4], av.e[5], av.e[6] = u.Scheme, u.Opaque, u.Host, u.Path, u.RawQuery, u.Fragment
		if u.User != nil {
			av.e[2], av.e[7] = u.User.String(), "1"
		}
		return []any{av, true, ""}
	}
	n["net/url.splitHost"] = func(g *G, a []any) []any {
		u := &url.URL{Host: S(a[0])}
		return []any{u.Hostname(), u.Port()}
	}
	n["net/url.build"] = func(g *G, a []any) []any {
		u := &url.URL{Scheme: S(a[0]), Opaque: S(a[1]), Host: S(a[4]), Path: S(a[5]), RawQuery: S(a[6]), Fragment: S(a[7])}
		if a[3].(bool) {
			n, p, ok := userParts(S(a[2]))
			if ok {
				u.User = url.UserPassword(n, p)
			} else {
				u.User = url.User(n)
			}
		}
		return one(u.String())
	}
	n["net/url.parseQuery"] = func(g *G, a []any) []any {
		v, _ := url.ParseQuery(S(a[0]))
		var ks, vs []string
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			for _, x := range v[k] {
				ks, vs = append(ks, k), append(vs, x)
			}
		}
		if ks == nil {
			return []any{mkStrSlice([]string{}), mkStrSlice([]string{})}
		}
		return []any{mkStrSlice(ks), mkStrSlice(vs)}
	}
	n["net/url.encodeValues"] = func(g *G, a []any) []any {
		v := url.Values{}
		m := a[0].(*MapVal)
		for _, e := range m.m {
			v[e.k.(string)] = strSlice(e.v)
		}
		return one(v.Encode())
	}
	n["net/url.userParts"] = func(g *G, a []any) []any { n, p, ok := userParts(S(a[0])); return []any{n, p, ok} }
	n["net/url.QueryEscape"] = func(g *G, a []any) []any { return one(url.QueryEscape(S(a[0]))) }
	n["net/url.PathEscape"] = func(g *G, a []any) []any { return one(url.PathEscape(S(a[0]))) }
	n["net/url.unescape"] = func(g *G, a []any) []any {
		r, err := url.QueryUnescape(S(a[0]))
		return []any{r, err == nil}
	}
	// net/netip
	n["net/netip.canon"] = func(g *G, a []any) []any {
		ad, err := netip.ParseAddr(S(a[0]))
		if err != nil {
			return []any{"", false}
		}
		return []any{ad.String(), true}
	}
	n["net/netip.canonPrefix"] = func(g *G, a []any) []any {
		p, err := netip.ParsePrefix(S(a[0]))
		if err != nil {
			return []any{"", false}
		}
		return []any{p.String(), true}
	}
	n["net/netip.flag"] = func(g *G, a []any) []any {
		if S(a[0]) == "" {
			return one(false)
		}
		ad := netip.MustParseAddr(S(a[0]))
		var r bool
		switch S(a[1]) {
		case "4":
			r = ad.Is4()
		case "6":
			r = ad.Is6()
		case "loopback":
			r = ad.IsLoopback()
		case "private":
			r = ad.IsPrivate()
		case "linklocal":
			r = ad.IsLinkLocalUnicast()
		case "unspecified":
			r = ad.IsUnspecified()
		case "global":
			r = ad.IsGlobalUnicast()
		case "multicast":
			r = ad.IsMulticast()
		}
		return one(r)
	}
	n["net/netip.unmap"] = func(g *G, a []any) []any {
		if S(a[0]) == "" {
			return one("")
		}
		return one(netip.MustParseAddr(S(a[0])).Unmap().String())
	}
	n["net/netip.contains"] = func(g *G, a []any) []any {
		if S(a[1]) == "" {
			return one(false)
		}
		return one(netip.MustParsePrefix(S(a[0])).Contains(netip.MustParseAddr(S(a[1]))))
	}
	n["net/netip.quote"] = func(g *G, a []any) []any { return one(strconv.Quote(S(a[0]))) }
}

func userParts(raw string) (string, string, bool) {
	u, err := url.Parse("x://" + raw + "@h")
	if err != nil || u.User == nil {
		return raw, "", false
	}
	p, ok := u.User.Password()
	return u.User.Username(), p, ok
}
