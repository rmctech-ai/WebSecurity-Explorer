/* Real Go in the browser: a Go interpreter (built on Go's own parser + type checker)
   compiled to WebAssembly. Loaded the first time you press RUN (~3 MB compressed), then cached. */
window.GoRunner = (function () {
  let loading = null, ready = false;
  function load() {
    if (ready) return Promise.resolve();
    if (loading) return loading;
    loading = new Promise((resolve, reject) => {
      const start = async () => {
        try {
          const go = new Go();
          const url = 'assets/goplay.wasm';
          let inst;
          if (WebAssembly.instantiateStreaming) {
            try { inst = (await WebAssembly.instantiateStreaming(fetch(url), go.importObject)).instance; }
            catch (e) { inst = null; }
          }
          if (!inst) { const buf = await (await fetch(url)).arrayBuffer(); inst = (await WebAssembly.instantiate(buf, go.importObject)).instance; }
          go.run(inst);
          const t0 = Date.now();
          while (!window.goPlayReady) { if (Date.now() - t0 > 10000) throw new Error('Go engine did not start'); await new Promise(r => setTimeout(r, 20)); }
          ready = true; resolve();
        } catch (e) { reject(e); }
      };
      if (window.Go) return start();
      const s = document.createElement('script'); s.src = 'js/wasm_exec.js'; s.onload = start;
      s.onerror = () => reject(new Error('Could not load the Go engine. Check your connection and try again.'));
      document.head.appendChild(s);
    });
    loading.catch(() => { loading = null; });
    return loading;
  }
  async function run(code) { await load(); const r = await window.goPlayRun(code); return { out: r.out, err: r.err, exit: r.exit, compile: r.compile, ms: r.ms }; }
  async function format(code) { await load(); const r = window.goPlayFormat(code); return { out: r.out, err: r.err }; }
  return { load, run, format, ready: () => ready };
})();

/* Turns a lesson snippet into a complete program (same rules as tools/verify.js). */
window.GoProgram = (function () {
  const PKGS = ['fmt', 'strings', 'strconv', 'errors', 'math', 'sort', 'slices', 'time', 'sync', 'os', 'unicode', 'bytes', 'io', 'hash', 'encoding/json', 'encoding/hex', 'encoding/base64', 'crypto/sha256', 'crypto/sha512', 'crypto/md5', 'crypto/hmac', 'crypto/subtle', 'crypto/rand', 'crypto/aes', 'crypto/cipher', 'crypto/ed25519', 'crypto/ecdh', 'crypto/pbkdf2', 'crypto/hkdf', 'html', 'net/url', 'net/netip', 'regexp', 'net/http', 'log', 'net/http/httptest'];
  const tabify = s => s.split('\n').map(l => { const m = l.match(/^( {4})+/); return m ? '\t'.repeat(m[0].length / 4) + l.slice(m[0].length) : l; }).join('\n');
  function program(code) {
    code = tabify(code);
    if (/^package /m.test(code)) return code.replace(/\s*$/, '\n');
    const used = PKGS.filter(p => { const n = p.split('/').pop(); return new RegExp('\\b' + n + '\\.').test(code); })
      ;
    const imp = used.length ? 'import (\n' + used.map(p => `\t"${p}"`).join('\n') + '\n)\n\n' : '';
    if (/^(func|type) /m.test(code)) return `package main\n\n${imp}${code}\n`;
    return `package main\n\n${imp}func main() {\n${code.split('\n').map(l => l ? '\t' + l : l).join('\n')}\n}\n`;
  }
  const isSnippet = code => !/^package /m.test(code) && !/^(func|type) /m.test(code);
  return { program, tabify, isSnippet };
})();
