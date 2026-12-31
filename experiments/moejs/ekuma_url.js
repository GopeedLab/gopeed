// HTTP URL adapter for the evaluated extension paths. Backed by Go net/url;
// this is not a complete WHATWG URL implementation or a production replacement.
(() => {
  const decode = value => decodeURIComponent(value.replace(/\+/g, ' '));
  const encode = value => encodeURIComponent(String(value)).replace(/%20/g, '+').replace(/[!'()~]/g, c => '%' + c.charCodeAt(0).toString(16).toUpperCase());
  class URLSearchParams {
    constructor(input = '', update) {
      this._update = update;
      this._pairs = typeof input === 'string'
        ? input.replace(/^\?/, '').split('&').filter(Boolean).map(part => { const i = part.indexOf('='); return i < 0 ? [decode(part), ''] : [decode(part.slice(0, i)), decode(part.slice(i + 1))]; })
        : input && typeof input[Symbol.iterator] === 'function' ? Array.from(input, p => [String(p[0]), String(p[1])]) : Object.entries(input).map(([k,v]) => [k,String(v)]);
    }
    _changed() { this._update?.(this.toString()); }
    append(k,v) { this._pairs.push([String(k),String(v)]); this._changed(); }
    delete(k,v) { this._pairs = this._pairs.filter(p => p[0] !== String(k) || (v !== undefined && p[1] !== String(v))); this._changed(); }
    get(k) { return this._pairs.find(p => p[0] === String(k))?.[1] ?? null; }
    getAll(k) { return this._pairs.filter(p => p[0] === String(k)).map(p => p[1]); }
    has(k,v) { return this._pairs.some(p => p[0] === String(k) && (v === undefined || p[1] === String(v))); }
    set(k,v) { const i = this._pairs.findIndex(p => p[0] === String(k)); this.delete(k); this._pairs.splice(i < 0 ? this._pairs.length : i, 0, [String(k),String(v)]); this._changed(); }
    sort() { this._pairs.sort((a,b) => a[0] < b[0] ? -1 : a[0] > b[0] ? 1 : 0); this._changed(); }
    toString() { return this._pairs.map(([k,v]) => encode(k) + '=' + encode(v)).join('&'); }
    *entries() { yield* this._pairs.map(p => [...p]); }
    *keys() { for (const p of this._pairs) yield p[0]; }
    *values() { for (const p of this._pairs) yield p[1]; }
    [Symbol.iterator]() { return this.entries(); }
    forEach(fn, that) { for (const [k,v] of this._pairs) fn.call(that,v,k,this); }
    get size() { return this._pairs.length; }
  }
  class URL {
    constructor(input, base) { this._read(String(input), base === undefined ? '' : String(base)); }
    _read(input, base='') { this._data = __evaluation_parse_url(input, base); this._params = new URLSearchParams(this._data.search, q => { this._data.search = q ? '?' + q : ''; this._refresh(); }); }
    _refresh() { this._data = __evaluation_parse_url(this._data.protocol + '//' + this._data.host + this._data.pathname + this._data.search + this._data.hash, ''); }
    toString() { return this.href; }
    toJSON() { return this.href; }
    get href() { return this._data.href; }
    set href(value) { this._read(String(value)); }
    get origin() { return this._data.origin; }
    get searchParams() { return this._params; }
    get host() { return this._data.host; }
    set host(value) { this._data.host = String(value); this._refresh(); }
    get hostname() { return this._data.hostname; }
    set hostname(value) { this.host = value + (this.port ? ':' + this.port : ''); }
    get port() { return this._data.port; }
    set port(value) { this.host = this.hostname + (value ? ':' + value : ''); }
    get protocol() { return this._data.protocol; }
    set protocol(value) { this._data.protocol = String(value).replace(/:$/, '') + ':'; this._refresh(); }
    get pathname() { return this._data.pathname; }
    set pathname(value) { this._data.pathname = String(value); this._refresh(); }
    get search() { return this._data.search; }
    set search(value) { const q=String(value); this._data.search=q && !q.startsWith('?') ? '?' + q : q; this._refresh(); this._params=new URLSearchParams(q, q=>{this._data.search=q?'?'+q:'';this._refresh()}); }
    get hash() { return this._data.hash; }
    set hash(value) { this._data.hash = String(value).replace(/^([^#])/, '#$1'); this._refresh(); }
    static canParse(input,base) { try { new URL(input,base); return true; } catch { return false; } }
  }
  globalThis.URL = URL;
  globalThis.URLSearchParams = URLSearchParams;
  globalThis.global = globalThis;
  globalThis.window = globalThis;
  globalThis.location = new URL('http://localhost');
  globalThis.console = {log(){},debug(){},info(){},warn(){},error(){}};
  globalThis.DOMException ||= class DOMException extends Error { constructor(message='',name='Error'){super(message);this.name=name;} };
  // Snapshot request bodies while the VM owns the values.
  globalThis.__evaluation_request_json = request => JSON.stringify({...request, body: request.body instanceof ArrayBuffer ? Array.from(new Uint8Array(request.body)) : ArrayBuffer.isView(request.body) ? Array.from(new Uint8Array(request.body.buffer,request.body.byteOffset,request.body.byteLength)) : request.body});
})();
