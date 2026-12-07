<script lang="ts">
	import '../../app.css';
	import { API_HOST } from '../../lib/utils/apiHost';
	import Logo from '../../lib/components/auth/Logo.svelte';
	import LangSwitch from '../../lib/components/LangSwitch.svelte';
	import { createI18n, setI18n } from '../../lib/i18n/i18n.svelte';
	import { dev } from '../../lib/i18n/developers';

	import { onMount } from 'svelte';

	let { data } = $props();
	const i18n = createI18n(data.lang);
	setI18n(i18n);
	const t = $derived(dev[i18n.lang]);

	// Tema: cookie erapay_theme (dibagi dengan dasbor); bawaan gelap, "system" mengikuti OS saat halaman dimuat.
	let theme = $state<'dark' | 'light'>(data.theme);
	function flip() {
		theme = theme === 'dark' ? 'light' : 'dark';
		document.cookie = `erapay_theme=${theme}; path=/; max-age=31536000; samesite=lax`;
	}
	// Menu samping menyorot section yang sedang dibaca.
	let active = $state('overview');
	onMount(() => {
		if (data.followOS && matchMedia('(prefers-color-scheme: light)').matches) theme = 'light';
		const io = new IntersectionObserver((es) => es.forEach((e) => e.isIntersecting && (active = e.target.id)), { rootMargin: '-80px 0px -65% 0px' });
		main?.querySelectorAll('section[id]').forEach((s) => io.observe(s));
		return () => io.disconnect();
	});
	const REF = ['endpoints', 'try'];
	const FICO = ['{ }', '◆', '#', '⇄', '≡', '↻']; // ikon kartu fitur, urutan sama dengan t.features

	const BASE = `${API_HOST}/v1`;
	const html = (s: string) => s.replaceAll('{base}', BASE);
	// Urutan EP = urutan keterangan t.ep di kamus.
	const EP = [
		['POST', '/v1/payments'],
		['GET', '/v1/payments/{id}'],
		['GET', '/v1/payments'],
		['POST', '/v1/payments/{id}/inquiry'],
		['GET', '/v1/payments/{id}/timeline'],
		['GET', '/v1/reports/summary'],
		['GET', '/v1/balance'],
		['GET', '/v1/settlement/unsettled'],
		['GET', '/v1/api-keys/self'],
		['POST', '/v1/sandbox/payments/{id}/simulate']
	];

	// Pencarian: mencari di teks section yang sedang tampil (bahasa aktif, termasuk contoh kode).
	let q = $state('');
	let main = $state<HTMLElement>();
	let qi = $state<HTMLInputElement>();
	let results = $state<{ id: string; title: string; snip: string }[]>([]);
	$effect(() => {
		const term = q.trim().toLowerCase();
		void i18n.lang; // cari ulang saat bahasa berganti
		const out: typeof results = [];
		if (term.length >= 2 && main) {
			for (const s of main.querySelectorAll('section[id]')) {
				const text = (s.textContent ?? '').replace(/\s+/g, ' ');
				const i = text.toLowerCase().indexOf(term);
				if (i < 0) continue;
				out.push({ id: s.id, title: s.querySelector('h1,h2')?.textContent ?? s.id, snip: (i > 40 ? '…' : '') + text.slice(Math.max(0, i - 40), i + 90) + '…' });
			}
		}
		results = out;
	});
	function jump(id: string) {
		q = '';
		document.getElementById(id)?.scrollIntoView({ behavior: 'smooth', block: 'start' });
	}
	function onKey(e: KeyboardEvent) {
		const el = e.target as HTMLElement;
		if (e.key === '/' && !/INPUT|TEXTAREA/.test(el.tagName)) (e.preventDefault(), qi?.focus());
	}
	// Tautan data-go di dalam teks ({@html}) menggulir ke section tanpa menulis #anchor.
	function inline(e: MouseEvent) {
		const id = (e.target as HTMLElement).closest<HTMLElement>('[data-go]')?.dataset.go;
		if (id) (e.preventDefault(), jump(id));
	}

	// Konsol "Coba langsung": request lewat /developers/try (API tidak membuka CORS). Key hanya di memori halaman.
	let tKey = $state('');
	let tIdx = $state(0);
	let tPid = $state('');
	let tQuery = $state('');
	let tBody = $state('');
	let tIdem = $state('');
	let tBusy = $state(false);
	let tErr = $state('');
	let tOut = $state<{ status: number; ms: number; headers: Record<string, string>; body: string } | null>(null);
	const tEp = $derived(EP[tIdx]);
	const tPath = $derived(tEp[1].replace('{id}', tPid.trim() || '{id}'));

	function pick(i: number) {
		tIdx = i;
		tOut = null;
		tErr = '';
		const rnd = Date.now().toString(36);
		tBody = i === 0 ? JSON.stringify({ merchant_reference: 'TRY-' + rnd, amount: 10000, currency: 'IDR', payment_method: 'QRIS' }, null, 2) : i === 3 ? '{}' : i === 9 ? '{"outcome":"paid"}' : '';
		tIdem = i === 0 ? 'try-' + rnd : '';
	}
	pick(0);
	const pretty = (s: string) => {
		try {
			return JSON.stringify(JSON.parse(s), null, 2);
		} catch {
			return s;
		}
	};
	const compact = (s: string) => {
		try {
			return JSON.stringify(JSON.parse(s));
		} catch {
			return s;
		}
	};
	const tCurl = $derived(
		`curl${tEp[0] === 'POST' ? ' -X POST' : ''} '${BASE.replace(/\/v1$/, '')}${tPath}${tQuery.trim() ? '?' + tQuery.trim() : ''}' \\\n  -H "Authorization: Bearer $EPAY_KEY"` +
			(tIdem.trim() ? ` \\\n  -H "Idempotency-Key: ${tIdem.trim()}"` : '') +
			(tEp[0] === 'POST' ? ` \\\n  -H "Content-Type: application/json" \\\n  -d '${compact(tBody)}'` : '')
	);
	async function send() {
		tErr = '';
		if (!tKey.trim()) return void (tErr = t.tryNoKey);
		if (tEp[1].includes('{id}') && !tPid.trim()) return void (tErr = t.tryId + ' ?');
		tBusy = true;
		try {
			const r = await fetch('/developers/try', {
				method: 'POST',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify({ method: tEp[0], path: tPath, query: tQuery.trim(), key: tKey.trim(), idempotency: tIdem.trim(), body: tBody })
			});
			const o = await r.json();
			if (!r.ok) tErr = o.message ?? 'error';
			else if (o.status === 0) tErr = t.tryNet;
			else tOut = { ...o, body: pretty(o.body) };
		} catch {
			tErr = t.tryNet;
		} finally {
			tBusy = false;
		}
	}
	const LANGS = ['cURL', 'Node.js', 'Python', 'PHP', 'Go'] as const;
	type Lang = (typeof LANGS)[number];
	let createLang = $state<Lang>('cURL');
	let hookLang = $state<Lang>('Node.js');
	let copied = $state('');

	// Tautan "di halaman ini": gulir halus tanpa menulis #anchor ke URL.
	function goto(e: MouseEvent, id: string) {
		e.preventDefault();
		document.getElementById(id)?.scrollIntoView({ behavior: 'smooth', block: 'start' });
	}

	// Pewarna sintaks ringan per bahasa (tanpa dependensi); keluaran sudah di-escape.
	type Syn = 'sh' | 'js' | 'py' | 'php' | 'go' | 'json' | 'http';
	const SYN: Record<Lang, Syn> = { cURL: 'sh', 'Node.js': 'js', Python: 'py', PHP: 'php', Go: 'go' };
	const KW: Record<Syn, string> = {
		sh: 'curl printf openssl',
		js: 'const let var await async function return new if else for of in import export from',
		py: 'import from def return if else elif for in not and or as with try except',
		php: 'function return if else isset foreach as new',
		go: 'func return if else var for range',
		json: '',
		http: ''
	};
	const LIT = new Set(['true', 'false', 'null', 'undefined', 'nil', 'True', 'False', 'None']);
	const COMMENT: Record<Syn, string> = { sh: '#', js: '//', py: '#', php: '//', go: '//', json: '', http: '' };
	const esc = (t: string) => t.replace(/&/g, '&amp;').replace(/</g, '&lt;');

	function highlight(text: string, syn: Syn): string {
		const kw = new Set(KW[syn].split(' '));
		const c = COMMENT[syn];
		const q = String.raw`"(?:\\.|[^"\\])*"`;
		const re = new RegExp(
			[
				c ? `(?<com>${c}[^\n]*)` : '(?<com>(?!))',
				`(?<key>${q}(?=\s*:))`,
				String.raw`(?<str>${q}|'(?:\\.|[^'\\])*'|` + '`(?:\\\\.|[^`\\\\])*`)',
				syn === 'sh' ? String.raw`(?<flag>(?<=\s)--?[A-Za-z][\w-]*)` : '(?<flag>(?!))',
				syn === 'http' ? '(?<hdr>^[A-Za-z-]+(?=:))' : '(?<hdr>(?!))',
				String.raw`(?<var>\$\{?[A-Za-z_]\w*\}?)`,
				String.raw`(?<num>\b\d+(?:\.\d+)?\b)`,
				String.raw`(?<word>[A-Za-z_]\w*)`
			].join('|'),
			'gm'
		);
		let out = '';
		let last = 0;
		for (const m of text.matchAll(re)) {
			out += esc(text.slice(last, m.index));
			last = m.index + m[0].length;
			const g = m.groups!;
			let cls = '';
			if (g.com) cls = 'com';
			else if (g.key) cls = 'key';
			else if (g.str) cls = 'str';
			else if (g.flag) cls = 'flag';
			else if (g.hdr) cls = 'key';
			else if (g.var) cls = 'var';
			else if (g.num) cls = 'num';
			else if (g.word) cls = kw.has(g.word) ? (syn === 'sh' ? 'fn' : 'kw') : LIT.has(g.word) ? 'lit' : text[last] === '(' ? 'fn' : '';
			out += cls ? `<span class="t-${cls}">${esc(m[0])}</span>` : esc(m[0]);
		}
		return out + esc(text.slice(last));
	}

	async function copy(id: string, text: string) {
		try {
			await navigator.clipboard.writeText(text);
			copied = id;
			setTimeout(() => (copied = ''), 1500);
		} catch {
			copied = '';
		}
	}

	const body = JSON.stringify({ merchant_reference: 'ORD-1001', amount: 100000, currency: 'IDR', payment_method: 'QRIS' }, null, 2);
	const create: Record<Lang, string> = {
		cURL: `curl -X POST ${BASE}/payments \\
  -H "Authorization: Bearer $EPAY_KEY" \\
  -H "Idempotency-Key: ord-1001-try1" \\
  -H "Content-Type: application/json" \\
  -d '${body}'`,
		'Node.js': `const res = await fetch("${BASE}/payments", {
  method: "POST",
  headers: {
    Authorization: \`Bearer \${process.env.EPAY_KEY}\`,
    "Idempotency-Key": "ord-1001-try1",
    "Content-Type": "application/json",
  },
  body: JSON.stringify({
    merchant_reference: "ORD-1001",
    amount: 100000,
    currency: "IDR",
    payment_method: "QRIS",
  }),
});
const payment = await res.json();`,
		Python: `import os, requests

r = requests.post(
    "${BASE}/payments",
    headers={"Authorization": f"Bearer {os.environ['EPAY_KEY']}", "Idempotency-Key": "ord-1001-try1"},
    json={
        "merchant_reference": "ORD-1001",
        "amount": 100000,
        "currency": "IDR",
        "payment_method": "QRIS",
    },
    timeout=15,
)
payment = r.json()`,
		PHP: `<?php
$ch = curl_init("${BASE}/payments");
curl_setopt_array($ch, [
  CURLOPT_POST => true,
  CURLOPT_RETURNTRANSFER => true,
  CURLOPT_HTTPHEADER => [
    "Authorization: Bearer " . getenv("EPAY_KEY"),
    "Idempotency-Key: ord-1001-try1",
    "Content-Type: application/json",
  ],
  CURLOPT_POSTFIELDS => '${body}',
]);
$payment = json_decode(curl_exec($ch), true);`,
		Go: `req, _ := http.NewRequest("POST", "${BASE}/payments",
    strings.NewReader(\`${body}\`))
req.Header.Set("Authorization", "Bearer "+os.Getenv("EPAY_KEY"))
req.Header.Set("Idempotency-Key", "ord-1001-try1")
req.Header.Set("Content-Type", "application/json")
res, err := http.DefaultClient.Do(req)`
	};
	// Contoh JSON dibentuk dari objek supaya selalu rapi (indentasi 2 spasi, satu properti per baris).
	const pj = (o: unknown) => JSON.stringify(o, null, 2);
	const FEE = { bearer: 'merchant', mdr_fee: 700, platform_fee: 1000, merchant_net: 98300 };
	const PAY = { id: '…', merchant_reference: 'ORD-1001', amount: 100000, currency: 'IDR', payment_method: 'QRIS' };
	const created = pj({ ...PAY, status: 'pending', settlement_status: 'not_expected', fee: FEE, qr_code: { type: 'provider_defined', value: '00020101…' }, expires_at: '…' });

	const hook: Record<Lang, string> = {
		cURL: `# Uji manual: hitung v1 lalu bandingkan dengan header X-EraPay-Signature
T=1760000000
printf '%s.%s' "$T" "$RAW_BODY" | openssl dgst -sha256 -hmac "$WHSEC" -hex`,
		'Node.js': `import crypto from "node:crypto";
export function verify(secret, header, rawBody, tol = 300) {
  const p = Object.fromEntries(header.split(",").map(s => s.trim().split("=")));
  if (Math.abs(Date.now() / 1000 - Number(p.t)) > tol) return false;
  const mac = crypto.createHmac("sha256", secret).update(\`\${p.t}.\`).update(rawBody).digest("hex");
  return p.v1?.length === mac.length && crypto.timingSafeEqual(Buffer.from(mac), Buffer.from(p.v1));
}`,
		Python: `import hmac, hashlib, time

def verify(secret: str, header: str, raw: bytes, tol: int = 300) -> bool:
    p = dict(kv.strip().split("=", 1) for kv in header.split(","))
    if abs(time.time() - int(p["t"])) > tol:
        return False
    mac = hmac.new(secret.encode(), p["t"].encode() + b"." + raw, hashlib.sha256).hexdigest()
    return hmac.compare_digest(mac, p["v1"])`,
		PHP: `function verify(string $secret, string $header, string $raw, int $tol = 300): bool {
  parse_str(str_replace(',', '&', $header), $p);
  if (!isset($p['t'], $p['v1']) || abs(time() - (int)$p['t']) > $tol) return false;
  return hash_equals(hash_hmac('sha256', $p['t'] . '.' . $raw, $secret), $p['v1']);
}`,
		Go: `func Verify(secret, header string, raw []byte, tol time.Duration) bool {
    var t, v1 string
    for _, kv := range strings.Split(header, ",") {
        k, v, _ := strings.Cut(strings.TrimSpace(kv), "=")
        if k == "t" { t = v } else if k == "v1" { v1 = v }
    }
    ts, err := strconv.ParseInt(t, 10, 64)
    if err != nil || time.Since(time.Unix(ts, 0)).Abs() > tol { return false }
    m := hmac.New(sha256.New, []byte(secret))
    m.Write([]byte(t + ".")); m.Write(raw)
    return hmac.Equal([]byte(hex.EncodeToString(m.Sum(nil))), []byte(v1))
}`
	};
	const event = pj({ id: '<event id>', type: 'payment.succeeded', created_at: '…', data: { payment: { ...PAY, status: 'succeeded', final_at: '…', fee: FEE } } });
	const errBody = `HTTP/1.1 409 Conflict
Content-Type: application/problem+json
Retry-After: 2

${pj({ type: 'urn:erapay:error:IDEMPOTENCY_CONFLICT', title: 'Conflict', status: 409, detail: 'Idempotency-Key was used with a different request', instance: '/v1/payments', code: 'IDEMPOTENCY_CONFLICT', request_id: '…', retryable: false })}`;

	// Teks keterangan ada di kamus (urutan sama dengan daftar ini); metode, path, dan kode tidak diterjemahkan.
	const ERR = [
		['400', 'VALIDATION_ERROR'],
		['401', 'UNAUTHORIZED · HMAC_REQUIRED · HMAC_DISABLED · INVALID_SIGNATURE · TIMESTAMP_SKEW · NONCE_REPLAY'],
		['403', 'FORBIDDEN · MERCHANT_NOT_ACTIVE · IP_NOT_ALLOWED'],
		['404', 'PAYMENT_NOT_FOUND'],
		['409', 'IDEMPOTENCY_CONFLICT · NOT_SENT_TO_GATEWAY · AMOUNT_MISMATCH · NOT_SIMULATABLE'],
		['415', 'VALIDATION_ERROR'],
		['422', 'GATEWAY_REJECTED · …'],
		['429', 'RATE_LIMITED'],
		['502', 'INQUIRY_FAILED'],
		['503', 'INQUIRY_NOT_SUPPORTED · HMAC_UNAVAILABLE'],
		['5xx', 'INTERNAL_ERROR · GATEWAY_TIMEOUT']
	];
	const STATES = ['pending', 'succeeded', 'failed', 'expired', 'cancelled', 'unknown'];

	// Contoh "cek status manual": POST inquiry, lalu GET untuk membaca hasilnya.
	let checkLang = $state<Lang>('cURL');
	const check: Record<Lang, string> = {
		cURL: `curl -X POST ${BASE}/payments/$PAYMENT_ID/inquiry \\
  -H "Authorization: Bearer $EPAY_KEY" \\
  -H "Content-Type: application/json" -d '{}'

curl ${BASE}/payments/$PAYMENT_ID -H "Authorization: Bearer $EPAY_KEY"`,
		'Node.js': `const h = { Authorization: "Bearer " + process.env.EPAY_KEY, "Content-Type": "application/json" };
const chk = await fetch("${BASE}/payments/" + id + "/inquiry", { method: "POST", headers: h, body: "{}" });
if (chk.ok) {
  const p = await (await fetch("${BASE}/payments/" + id, { headers: h })).json();
  console.log(p.status); // pending | succeeded | failed | expired | cancelled | unknown
}`,
		Python: `import os, requests

h = {"Authorization": f"Bearer {os.environ['EPAY_KEY']}"}
r = requests.post(f"${BASE}/payments/{pid}/inquiry", headers=h, json={}, timeout=40)
if r.ok:
    print(requests.get(f"${BASE}/payments/{pid}", headers=h, timeout=15).json()["status"])`,
		PHP: `<?php
$h = ["Authorization: Bearer " . getenv("EPAY_KEY"), "Content-Type: application/json"];
$ch = curl_init("${BASE}/payments/$id/inquiry");
curl_setopt_array($ch, [CURLOPT_POST => true, CURLOPT_RETURNTRANSFER => true,
  CURLOPT_HTTPHEADER => $h, CURLOPT_POSTFIELDS => "{}", CURLOPT_TIMEOUT => 40]);
curl_exec($ch);
$ok = curl_getinfo($ch, CURLINFO_HTTP_CODE) === 200; // lalu GET /payments/$id`,
		Go: `req, _ := http.NewRequest("POST", "${BASE}/payments/"+id+"/inquiry", strings.NewReader("{}"))
req.Header.Set("Authorization", "Bearer "+os.Getenv("EPAY_KEY"))
req.Header.Set("Content-Type", "application/json")
res, err := (&http.Client{Timeout: 40 * time.Second}).Do(req)
// res.StatusCode == 200 → baca ulang dengan GET /payments/{id}`
	};

	// Contoh tanda tangan HMAC per request (query kanonik diberikan pemanggil; kosong bila tidak ada query).
	let signLang = $state<Lang>('Node.js');
	const sign: Record<Lang, string> = {
		cURL: `BODY='{"merchant_reference":"ORD-1001","amount":100000,"currency":"IDR","payment_method":"QRIS"}'
T=$(date +%s); N=$(openssl rand -hex 16)
H=$(printf '%s' "$BODY" | openssl dgst -sha256 -hex | awk '{print $NF}')
S=$(printf 'HMAC-SHA256\\nPOST\\n/v1/payments\\n\\n%s\\n%s\\n%s' "$T" "$N" "$H" \\
  | openssl dgst -sha256 -hmac "$HMAC_SECRET" -hex | awk '{print $NF}')
curl -X POST ${BASE}/payments -H "Content-Type: application/json" -H "Idempotency-Key: ord-1001-try1" \\
  -H "X-Api-Key: $KEY_REF" -H "X-Api-Timestamp: $T" -H "X-Api-Nonce: $N" -H "X-Api-Signature: $S" -d "$BODY"`,
		'Node.js': `import crypto from "node:crypto";
export function sign(secret, keyRef, method, path, query = "", body = "") {
  const t = String(Math.floor(Date.now() / 1000)), nonce = crypto.randomUUID();
  const toSign = ["HMAC-SHA256", method.toUpperCase(), path, query, t, nonce,
    crypto.createHash("sha256").update(body).digest("hex")].join("\\n");
  const sig = crypto.createHmac("sha256", secret).update(toSign).digest("hex");
  return { "X-Api-Key": keyRef, "X-Api-Timestamp": t, "X-Api-Nonce": nonce, "X-Api-Signature": sig };
}`,
		Python: `import hashlib, hmac, time, uuid

def sign(secret, key_ref, method, path, query="", body=b""):
    t, nonce = str(int(time.time())), uuid.uuid4().hex
    to_sign = "\\n".join(["HMAC-SHA256", method.upper(), path, query, t, nonce, hashlib.sha256(body).hexdigest()])
    sig = hmac.new(secret.encode(), to_sign.encode(), hashlib.sha256).hexdigest()
    return {"X-Api-Key": key_ref, "X-Api-Timestamp": t, "X-Api-Nonce": nonce, "X-Api-Signature": sig}`,
		PHP: `function sign(string $secret, string $keyRef, string $method, string $path, string $query = '', string $body = ''): array {
  $t = (string) time(); $nonce = bin2hex(random_bytes(16));
  $toSign = implode("\\n", ['HMAC-SHA256', strtoupper($method), $path, $query, $t, $nonce, hash('sha256', $body)]);
  return ['X-Api-Key' => $keyRef, 'X-Api-Timestamp' => $t, 'X-Api-Nonce' => $nonce,
    'X-Api-Signature' => hash_hmac('sha256', $toSign, $secret)];
}`,
		Go: `func Sign(secret, keyRef, method, path, query string, body []byte) map[string]string {
    t := strconv.FormatInt(time.Now().Unix(), 10)
    nb := make([]byte, 16); rand.Read(nb); nonce := hex.EncodeToString(nb)
    sum := sha256.Sum256(body)
    toSign := strings.Join([]string{"HMAC-SHA256", strings.ToUpper(method), path, query, t, nonce, hex.EncodeToString(sum[:])}, "\\n")
    m := hmac.New(sha256.New, []byte(secret)); m.Write([]byte(toSign))
    return map[string]string{"X-Api-Key": keyRef, "X-Api-Timestamp": t, "X-Api-Nonce": nonce, "X-Api-Signature": hex.EncodeToString(m.Sum(nil))}
}`
	};
</script>

<svelte:head><title>{t.title}</title></svelte:head>
<svelte:window onkeydown={onKey} />

{#snippet tabs(cur: Lang, set: (l: Lang) => void)}
	<div class="tabs" role="tablist">
		{#each LANGS as l (l)}
			<button type="button" role="tab" aria-selected={cur === l} class:on={cur === l} onclick={() => set(l)}>{l}</button>
		{/each}
	</div>
{/snippet}

{#snippet code(id: string, label: string, text: string, syn: Syn)}
	<div class="code">
		<div class="bar"><span>{label}</span><button type="button" onclick={() => copy(id, text)}>{copied === id ? t.copied : t.copy}</button></div>
		<pre><code>{@html highlight(text, syn)}</code></pre>
	</div>
{/snippet}

<div class="dev" data-theme={theme}>
	<header class="top">
		<a class="brand" href="/"><Logo class="h-7" /><span>API</span></a>
		<span class="pill hide-sm">{t.doc}</span>
		<div class="srch">
			<svg class="si" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><circle cx="11" cy="11" r="7" /><path d="m20 20-3.5-3.5" /></svg>
			<input bind:this={qi} bind:value={q} type="search" placeholder={t.searchPh} aria-label={t.search} autocomplete="off" onkeydown={(e) => e.key === 'Escape' ? (q = '') : e.key === 'Enter' && results[0] && jump(results[0].id)} />
			<kbd>/</kbd>
			{#if q.trim().length >= 2}
				<div class="res" role="listbox" aria-label={t.search}>
					{#each results as r (r.id)}
						<button type="button" role="option" aria-selected="false" onclick={() => jump(r.id)}><b>{r.title}</b><span>{r.snip}</span></button>
					{:else}
						<p>{t.none.replace('{q}', q.trim())}</p>
					{/each}
				</div>
			{/if}
		</div>
		<code class="host hide-sm"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><circle cx="12" cy="12" r="9" /><path d="M3 12h18M12 3c3 3 3 15 0 18M12 3c-3 3-3 15 0 18" /></svg>{BASE}</code>
		<LangSwitch btnClass="dv-lang" />
		<button type="button" class="icon-btn" onclick={flip} aria-label={t.theme} title={t.theme}>
			{#if theme === 'dark'}
				<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><circle cx="12" cy="12" r="4" /><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4" /></svg>
			{:else}
				<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 12.8A9 9 0 1 1 11.2 3a7 7 0 0 0 9.8 9.8z" /></svg>
			{/if}
		</button>
		<a class="login" href="/login">{t.login}</a>
	</header>

	<div class="wrap">
		<nav aria-label={t.onPage}>
			<p>{t.guides}</p>
			{#each t.toc.filter(([id]) => !REF.includes(id)) as [id, label] (id)}
				<a href="/developers" class:on={active === id} onclick={(e) => goto(e, id)}>{label}</a>
			{/each}
			<p>{t.reference}</p>
			{#each t.toc.filter(([id]) => REF.includes(id)) as [id, label] (id)}
				<a href="/developers" class:on={active === id} onclick={(e) => goto(e, id)}>{label}{#if id === 'endpoints'}<span class="cnt">{EP.length}</span>{/if}</a>
			{/each}
		</nav>

		<!-- svelte-ignore a11y_no_noninteractive_element_interactions, a11y_click_events_have_key_events -->
		<main bind:this={main} onclick={inline}>
			<section id="overview">
				<span class="pill live"><i></i>REST API · JSON · HMAC-SHA256</span>
				<h1>EraPay API<br /><em>{t.heroTitle}<span class="caret"></span></em></h1>
				<p class="lead">{@html t.ovLead}</p>
				<div class="ctas">
					<a class="cta" href="/developers" onclick={(e) => goto(e, 'create')}>{t.ctaStart}</a>
					<a class="cta ghost" href="/developers" onclick={(e) => goto(e, 'signing')}>{t.ctaSign}</a>
				</div>
				<div class="stats">
					<div><b>{EP.length}</b><span>{t.statEp}</span></div>
					<div><b>{STATES.length}</b><span>{t.statSt}</span></div>
					<div><b>HMAC</b><span>{t.statHm}</span></div>
				</div>
				{@render code('hreq', 'request', `curl -sS ${BASE}/api-keys/self \\\n  -H "Authorization: Bearer epk_sbx_<secret>"`, 'sh')}
				{@render code('hres', 'response', `{\n  "environment": "sandbox",\n  "scopes": [ … ]\n}`, 'json')}
				<div class="grid">
					{#each t.features as [ft, d], i (ft)}<div class="feat"><span class="ico">{FICO[i]}</span><b>{ft}</b><span>{d}</span></div>{/each}
				</div>
				<p class="muted">{@html html(t.ovNote)}</p>
			</section>

			<section id="auth">
				<h2>{t.authH}</h2>
				<p>{@html t.authP}</p>
				{@render code('auth', 'Header', 'Authorization: Bearer epk_sbx_<secret>', 'http')}
				<p>{@html t.authSelf}</p>
				<div class="note">{@html t.authNote}</div>
			</section>

			<section id="signing">
				<h2>{t.signH}</h2>
				<div class="note ok">{@html t.signRec}</div>
				<p>{@html t.signP1}</p>
				<ul>{#each t.signModes as li (li)}<li>{@html li}</li>{/each}</ul>
				<p>{@html t.signP2}</p>
				{@render code('signfmt', 'string_to_sign', t.signFmt, 'json')}
				<p>{@html t.signP3}</p>
				{@render tabs(signLang, (l) => (signLang = l))}
				{@render code('sign', `HMAC · ${signLang}`, sign[signLang], SYN[signLang])}
			</section>

			<section id="idem">
				<h2>{t.idemH}</h2>
				<p>{@html t.idemP}</p>
				<ul>{#each t.idemList as li (li)}<li>{@html li}</li>{/each}</ul>
			</section>

			<section id="create">
				<h2>{t.createH}</h2>
				<p>{@html t.createP}</p>
				{@render tabs(createLang, (l) => (createLang = l))}
				{@render code('create', createLang, create[createLang], SYN[createLang])}
				{@render code('created', t.createRes, created, 'json')}
				<p>{@html t.createNote}</p>
			</section>

			<section id="status">
				<h2>{t.statusH}</h2>
				<table>
					<tbody>{#each STATES as s, i (s)}<tr><td><code>{s}</code></td><td>{t.states[i]}</td></tr>{/each}</tbody>
				</table>
				<p class="muted">{@html t.statusNote}</p>
			</section>

			<section id="check">
				<h2>{t.checkH}</h2>
				<p>{@html t.checkP1}</p>
				<ul>{#each t.checkSteps as li (li)}<li>{@html li}</li>{/each}</ul>
				{@render tabs(checkLang, (l) => (checkLang = l))}
				{@render code('check', checkLang, check[checkLang], SYN[checkLang])}
				{@render code('checked', '200', '{ "status": "ok" }', 'json')}
				<div class="scroll">
					<table>
						<tbody>{#each t.checkErr as [c, d] (c)}<tr><td><code>{c}</code></td><td>{d}</td></tr>{/each}</tbody>
					</table>
				</div>
				<p class="muted">{@html t.checkNote}</p>
			</section>

			<section id="endpoints">
				<h2>{t.epH}</h2>
				<div class="scroll">
					<table>
						<thead><tr>{#each t.epHead as h (h)}<th>{h}</th>{/each}<th></th></tr></thead>
						<tbody>
							{#each EP as [m, p], i (p + m)}
								<tr><td><span class="m {m.toLowerCase()}">{m}</span></td><td><code>{p}</code></td><td>{t.ep[i]}</td><td><button type="button" class="tbtn" onclick={() => (pick(i), jump('try'))}>{t.tryBtn}</button></td></tr>
							{/each}
						</tbody>
					</table>
				</div>
				<p class="muted">{@html t.epNote}</p>
			</section>

			<section id="try">
				<h2>{t.tryH}</h2>
				<p>{@html t.tryP}</p>
				<div class="try">
					<label class="wide">{t.tryKey}
						<input type="password" bind:value={tKey} placeholder={t.tryKeyPh} autocomplete="off" spellcheck="false" />
					</label>
					<label class="wide">{t.tryEp}
						<select value={tIdx} onchange={(e) => pick(Number(e.currentTarget.value))}>
							{#each EP as [m, p], i (p + m)}<option value={i}>{m} {p}</option>{/each}
						</select>
					</label>
					{#if tEp[1].includes('{id}')}<label>{t.tryId}<input bind:value={tPid} placeholder="…" spellcheck="false" /></label>{/if}
					{#if tEp[0] === 'GET'}<label>{t.tryQuery}<input bind:value={tQuery} spellcheck="false" /></label>{/if}
					{#if tEp[0] === 'POST'}
						<label>{t.tryIdem}<input bind:value={tIdem} spellcheck="false" /></label>
						<label class="wide">{t.tryBody}<textarea bind:value={tBody} spellcheck="false"></textarea></label>
					{/if}
				</div>
				<p class="muted">{t.tryWarn}</p>
				<div class="row">
					<button type="button" class="go" disabled={tBusy} onclick={send}>▶ {t.trySend}</button>
					<button type="button" class="ghost" onclick={() => copy('tcurl', tCurl)}>{copied === 'tcurl' ? t.copied : t.tryCurl}</button>
					{#if tErr}<span class="err">{tErr}</span>{/if}
				</div>
				{#if tOut}
					{@const s = tOut.status}
					<div class="row" style="margin-top:10px">
						<span class="st {s < 300 ? 'ok' : s < 500 ? 'warn' : 'bad'}">{s}</span>
						<span class="muted">{tOut.ms} {t.tryTime}</span>
						{#each Object.entries(tOut.headers) as [k, v] (k)}<span class="muted">{k}: {v}</span>{/each}
					</div>
					{@render code('tres', t.tryRes, tOut.body, 'json')}
				{:else}
					<p class="muted">{t.tryEmpty}</p>
				{/if}
			</section>

			<section id="webhook">
				<h2>{t.hookH}</h2>
				<p>{@html t.hookP1}</p>
				{@render code('event', t.hookPayload, event, 'json')}
				<p>{@html t.hookP2}</p>
				{@render tabs(hookLang, (l) => (hookLang = l))}
				{@render code('hook', `${t.verify} · ${hookLang}`, hook[hookLang], SYN[hookLang])}
				<ul>{#each t.hookList as li (li)}<li>{@html li}</li>{/each}</ul>
			</section>

			<section id="errors">
				<h2>{t.errH}</h2>
				<p>{@html t.errP}</p>
				{@render code('err', t.errFmt, errBody, 'http')}
				<div class="scroll">
					<table>
						<tbody>{#each ERR as [h, c], i (h + c)}<tr><td><code>{h}</code></td><td><code>{c}</code></td><td>{t.err[i]}</td></tr>{/each}</tbody>
					</table>
				</div>
			</section>

			<section id="limits">
				<h2>{t.limH}</h2>
				<ul>
					<li>{@html t.limRate}</li>
					<li>{@html t.limIp}</li>
				</ul>
				<div class="note">{@html t.limTips}</div>
			</section>

			<section id="sandbox">
				<h2>{t.sbH}</h2>
				<p>{@html t.sbP}</p>
				{@render code('sim', 'curl', `curl -X POST ${BASE}/sandbox/payments/<id>/simulate \\\n  -H "Authorization: Bearer epk_sbx_<secret>" \\\n  -H "Content-Type: application/json" \\\n  -d '{"outcome":"paid"}'   # paid | expired | failed`, 'sh')}
			</section>
		</main>
	</div>
</div>

<style>
	/* Token mengikuti gaya docs ARUS (--dv-*): gelap default, terang lewat data-theme="light". Blok kode tetap gelap di kedua tema. */
	.dev {
		--bg: #0a0e14; --bg2: #0e141c; --line: #1f2a38; --soft: #172130; --card: #111924; --text: #dbe4ee; --mut: #7e90a6;
		--ac: #06b6d4; --ink: #fff; --link: #22d3ee; --glass: rgba(10, 14, 20, 0.72); --get: #34d399; --post: #60a5fa;
		--code: #070b10; --codeline: #1f2a38; --hover: rgba(255, 255, 255, 0.05);
		min-height: 100vh; color: var(--text); font: 14px/1.65 'Plus Jakarta Sans', ui-sans-serif, system-ui, -apple-system, 'Segoe UI', sans-serif;
		background: var(--bg) radial-gradient(70% 340px at 50% 0, color-mix(in srgb, var(--ac) 14%, transparent), transparent) no-repeat;
	}
	.dev[data-theme='light'] {
		--bg: #f6f8fb; --bg2: #fff; --line: #dbe3ee; --soft: #e8eef6; --card: #fff; --text: #172233; --mut: #5f6f84;
		--link: #0e7490; --glass: rgba(246, 248, 251, 0.78); --get: #059669; --post: #2563eb; --code: #0f1722; --codeline: #1f2a38; --hover: rgba(15, 23, 42, 0.05);
	}
	.dev :global(a) { color: var(--link); }
	.top { position: sticky; top: 0; z-index: 5; display: flex; align-items: center; gap: 10px; padding: 9px 20px; background: var(--glass); border-bottom: 1px solid var(--line); backdrop-filter: blur(10px); }
	.brand { display: flex; align-items: center; gap: 8px; font-weight: 800; text-decoration: none; color: var(--text) !important; }
	.pill { display: inline-flex; align-items: center; gap: 6px; border: 1px solid var(--line); border-radius: 999px; padding: 2px 10px; background: var(--bg2); font: 11px ui-monospace, 'JetBrains Mono', Menlo, Consolas, monospace; color: var(--mut); }
	.pill.live i { width: 6px; height: 6px; border-radius: 50%; background: var(--get); box-shadow: 0 0 0 3px color-mix(in srgb, var(--get) 25%, transparent); }
	.srch { position: relative; flex: 1; max-width: 26rem; margin-left: auto; }
	.srch input { width: 100%; box-sizing: border-box; border: 1px solid var(--line); border-radius: 10px; padding: 7px 34px 7px 32px; background: var(--bg2); color: var(--text); font: inherit; font-size: 13px; }
	.srch input:focus { outline: 2px solid color-mix(in srgb, var(--ac) 55%, transparent); outline-offset: 1px; }
	.srch .si { position: absolute; left: 10px; top: 50%; width: 15px; height: 15px; transform: translateY(-50%); color: var(--mut); }
	.srch kbd { position: absolute; right: 8px; top: 50%; transform: translateY(-50%); border: 1px solid var(--line); border-radius: 5px; padding: 0 6px; font: 11px ui-monospace, Menlo, monospace; color: var(--mut); pointer-events: none; }
	.res { position: absolute; top: calc(100% + 6px); left: 0; right: 0; z-index: 10; max-height: 60vh; overflow-y: auto; border: 1px solid var(--line); border-radius: 12px; background: var(--card); box-shadow: 0 16px 40px rgba(0, 0, 0, 0.35); }
	.res button { display: block; width: 100%; padding: 9px 12px; border: 0; border-top: 1px solid var(--soft); background: none; color: var(--text); text-align: left; cursor: pointer; }
	.res button:first-child { border-top: 0; }
	.res button:hover { background: var(--hover); }
	.res b { display: block; font-size: 13px; }
	.res span { display: block; color: var(--mut); font-size: 11px; overflow-wrap: anywhere; }
	.res p { margin: 0; padding: 10px 12px; color: var(--mut); font-size: 13px; }
	.host { display: inline-flex; align-items: center; gap: 6px; border: 1px solid var(--line); border-radius: 10px; padding: 5px 10px; background: var(--bg2); color: var(--mut); font: 11px ui-monospace, Menlo, Consolas, monospace; }
	.host svg { width: 13px; height: 13px; }
	/* Tombol bahasa (LangSwitch): label kode bahasa tampil inline, warna ikut tema; badge bawaan komponen dinetralkan. */
	.dev :global(.dv-lang), .icon-btn { display: inline-flex; align-items: center; gap: 6px; height: 34px; min-width: 34px; box-sizing: border-box; padding: 0 10px; border: 1px solid var(--line); border-radius: 10px; background: var(--bg2); color: var(--text); font: 700 12px inherit; cursor: pointer; }
	.dev :global(.dv-lang:hover), .icon-btn:hover { background: var(--hover); }
	.dev :global(.dv-lang svg), .icon-btn svg { width: 16px; height: 16px; }
	.dev :global(.dv-lang span) { position: static !important; padding: 0 !important; background: none !important; color: var(--text) !important; font-size: 12px !important; line-height: 1 !important; }
	.icon-btn { justify-content: center; padding: 0; width: 34px; }
	.login { border: 1px solid var(--line); border-radius: 10px; padding: 5px 14px; background: var(--bg2); text-decoration: none; font-weight: 700; font-size: 13px; color: var(--text) !important; }

	.wrap { display: grid; grid-template-columns: 15rem minmax(0, 1fr); gap: 36px; max-width: 72rem; margin: 0 auto; padding: 28px 20px 80px; }
	nav { position: sticky; top: 64px; align-self: start; display: flex; flex-direction: column; gap: 2px; max-height: calc(100vh - 80px); overflow-y: auto; font-size: 13px; }
	nav p { margin: 14px 0 6px 10px; color: var(--mut); font-size: 10.5px; font-weight: 800; text-transform: uppercase; letter-spacing: 0.09em; }
	nav p:first-child { margin-top: 0; }
	nav a { display: flex; align-items: center; justify-content: space-between; padding: 6px 10px; border: 1px solid transparent; border-radius: 9px; color: var(--mut) !important; text-decoration: none; }
	nav a:hover { background: var(--hover); color: var(--text) !important; }
	nav a.on { border-color: color-mix(in srgb, var(--ac) 45%, transparent); background: color-mix(in srgb, var(--ac) 12%, transparent); color: var(--text) !important; font-weight: 700; }
	.cnt { border-radius: 999px; padding: 0 7px; background: var(--soft); color: var(--mut); font-size: 11px; }

	main { max-width: 48rem; }
	section { scroll-margin-top: 76px; margin-bottom: 48px; }
	h1 { margin: 14px 0 10px; font-size: clamp(30px, 5vw, 44px); font-weight: 800; line-height: 1.1; letter-spacing: -0.02em; }
	h1 em { display: block; font-style: normal; background: linear-gradient(90deg, #22d3ee, #818cf8); -webkit-background-clip: text; background-clip: text; color: transparent; }
	.caret { display: inline-block; width: 4px; height: 0.8em; margin-left: 6px; -webkit-text-fill-color: initial; background: var(--ac); animation: blink 1.1s steps(1) infinite; }
	@keyframes blink { 50% { opacity: 0; } }
	@media (prefers-reduced-motion: reduce) { .caret { animation: none; } }
	h2 { margin: 0 0 12px; font-size: 22px; font-weight: 800; letter-spacing: -0.01em; }
	.lead { font-size: 16px; color: var(--mut); }
	.note { margin: 14px 0; padding: 12px 16px; border: 1px solid var(--line); border-left: 3px solid var(--post); border-radius: 10px; background: var(--card); color: var(--text); }
	.note.ok { border-left-color: var(--get); }
	.note ul { margin: 8px 0 0; }
	.muted { color: var(--mut); }
	.ctas { display: flex; flex-wrap: wrap; gap: 10px; margin: 18px 0; }
	.cta { border: 1px solid var(--ac); border-radius: 10px; padding: 8px 18px; background: var(--ac); color: var(--ink) !important; font-weight: 800; text-decoration: none; }
	.cta.ghost { background: none; color: var(--link) !important; }
	.stats { display: flex; flex-wrap: wrap; gap: 10px; margin: 0 0 18px; }
	.stats div { display: flex; flex-direction: column; min-width: 7.5rem; padding: 10px 14px; border: 1px solid var(--line); border-radius: 12px; background: var(--card); }
	.stats b { font: 800 20px ui-monospace, Menlo, Consolas, monospace; color: var(--link); }
	.stats span { color: var(--mut); font-size: 12px; }
	.grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(14rem, 1fr)); gap: 12px; margin: 18px 0; }
	.feat { display: flex; flex-direction: column; gap: 6px; padding: 16px; border: 1px solid var(--line); border-radius: 14px; background: var(--card); }
	.feat > span:not(.ico) { color: var(--mut); font-size: 13px; }
	.ico { display: grid; place-items: center; width: 34px; height: 34px; border-radius: 9px; background: color-mix(in srgb, var(--ac) 14%, transparent); color: var(--link); font: 800 13px ui-monospace, Menlo, monospace; }
	code { font-family: ui-monospace, 'JetBrains Mono', 'Cascadia Code', Menlo, Consolas, monospace; font-size: 0.88em; background: color-mix(in srgb, var(--text) 9%, transparent); padding: 1px 6px; border-radius: 6px; }

	.code { margin: 12px 0; overflow: hidden; border: 1px solid var(--codeline); border-radius: 12px; background: var(--code); }
	.code .bar { display: flex; align-items: center; gap: 8px; padding: 7px 12px; border-bottom: 1px solid var(--codeline); background: rgba(255, 255, 255, 0.03); font: 11px ui-monospace, Menlo, Consolas, monospace; color: #7e90a6; }
	.code .bar::before { content: ''; flex: none; width: 10px; height: 10px; border-radius: 50%; background: #ef4444; box-shadow: 16px 0 #f59e0b, 32px 0 #22c55e; margin-right: 38px; }
	.code .bar span { flex: 1; }
	.code button { border: 1px solid #263445; border-radius: 7px; padding: 2px 10px; background: none; color: #c7d2e0; font: inherit; cursor: pointer; }
	.code button:hover { background: rgba(255, 255, 255, 0.07); }
	.code pre { margin: 0; padding: 14px; overflow-x: auto; }
	.code code { background: none; padding: 0; font-size: 12.5px; color: #d6e1ee; }
	.code :global(.t-com) { color: #5b6b80; font-style: italic; }
	.code :global(.t-str) { color: #86efac; }
	.code :global(.t-key) { color: #7dd3fc; }
	.code :global(.t-num) { color: #fcd34d; }
	.code :global(.t-kw) { color: #c4b5fd; }
	.code :global(.t-fn) { color: #93c5fd; }
	.code :global(.t-var) { color: #fcd34d; }
	.code :global(.t-flag) { color: #f9a8d4; }
	.code :global(.t-lit) { color: #fcd34d; }

	.tabs { display: inline-flex; flex-wrap: wrap; gap: 2px; margin-top: 12px; padding: 3px; border: 1px solid var(--line); border-radius: 10px; background: var(--bg2); }
	.tabs button { border: 0; border-radius: 7px; padding: 3px 12px; background: none; color: var(--mut); font: 700 12px inherit; cursor: pointer; }
	.tabs button.on { background: var(--ac); color: var(--ink); }
	.scroll { overflow-x: auto; }
	table { width: 100%; border-collapse: collapse; font-size: 13px; }
	th { text-align: left; color: var(--mut); font-size: 11px; text-transform: uppercase; letter-spacing: 0.05em; }
	td, th { padding: 8px 10px 8px 0; border-top: 1px solid var(--soft); vertical-align: top; }
	thead th { border-top: 0; }
	.m { border-radius: 6px; padding: 1px 8px; font: 800 11px ui-monospace, Menlo, monospace; }
	.m.get { background: color-mix(in srgb, var(--get) 16%, transparent); color: var(--get); }
	.m.post { background: color-mix(in srgb, var(--post) 16%, transparent); color: var(--post); }
	ul { padding-left: 20px; }

	.try { display: grid; grid-template-columns: repeat(auto-fit, minmax(14rem, 1fr)); gap: 10px; margin: 12px 0; }
	.try label { display: flex; flex-direction: column; gap: 4px; color: var(--mut); font-size: 11px; font-weight: 700; text-transform: uppercase; letter-spacing: 0.04em; }
	.try .wide { grid-column: 1 / -1; }
	.try input, .try select, .try textarea { box-sizing: border-box; width: 100%; border: 1px solid var(--line); border-radius: 9px; padding: 8px 10px; background: var(--bg2); color: var(--text); font: 13px ui-monospace, Menlo, Consolas, monospace; text-transform: none; letter-spacing: 0; }
	.try textarea { min-height: 7.5rem; resize: vertical; }
	.go, .ghost { border: 1px solid var(--ac); border-radius: 10px; padding: 7px 18px; font: inherit; font-weight: 800; cursor: pointer; }
	.go { background: var(--ac); color: var(--ink); }
	.go:disabled { opacity: 0.5; cursor: wait; }
	.ghost { background: none; color: var(--link); }
	.row { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
	.err { color: #ef4444; }
	.st { border-radius: 6px; padding: 1px 9px; font: 800 12px ui-monospace, Menlo, monospace; }
	.st.ok { background: color-mix(in srgb, var(--get) 18%, transparent); color: var(--get); }
	.st.warn { background: rgba(245, 158, 11, 0.18); color: #d97706; }
	.st.bad { background: rgba(239, 68, 68, 0.16); color: #ef4444; }
	.tbtn { border: 1px solid var(--line); border-radius: 7px; padding: 0 10px; background: none; color: var(--link); font: inherit; font-weight: 700; cursor: pointer; }
	.tbtn:hover { background: var(--hover); }

	@media (max-width: 860px) {
		.wrap { grid-template-columns: 1fr; padding: 16px; }
		nav { position: static; flex-direction: row; flex-wrap: wrap; max-height: none; }
		nav p, .hide-sm { display: none; }
		.top { flex-wrap: wrap; }
	}
</style>
