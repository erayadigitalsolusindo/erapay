<script lang="ts">
	import '../../app.css';
	import { API_HOST } from '../../lib/utils/apiHost';
	import Logo from '../../lib/components/auth/Logo.svelte';

	const BASE = `${API_HOST}/v1`;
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

	const body = '{"merchant_reference":"ORD-1001","amount":100000,"currency":"IDR","payment_method":"QRIS"}';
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
  body: JSON.stringify({ merchant_reference: "ORD-1001", amount: 100000, currency: "IDR", payment_method: "QRIS" }),
});
const payment = await res.json();`,
		Python: `import os, requests

r = requests.post(
    "${BASE}/payments",
    headers={"Authorization": f"Bearer {os.environ['EPAY_KEY']}", "Idempotency-Key": "ord-1001-try1"},
    json={"merchant_reference": "ORD-1001", "amount": 100000, "currency": "IDR", "payment_method": "QRIS"},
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
	const created = `{ "id": "…", "merchant_reference": "ORD-1001", "amount": 100000, "currency": "IDR",
  "payment_method": "QRIS", "status": "pending", "settlement_status": "not_expected",
  "fee": { "bearer": "merchant", "mdr_fee": 700, "platform_fee": 1000, "merchant_net": 98300 },
  "qr_code": { "type": "provider_defined", "value": "00020101…" }, "expires_at": "…" }`;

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
	const event = `{ "id": "<event id>", "type": "payment.succeeded", "created_at": "…",
  "data": { "payment": { "id": "…", "merchant_reference": "ORD-1001", "amount": 100000, "currency": "IDR",
    "payment_method": "QRIS", "status": "succeeded", "final_at": "…",
    "fee": { "bearer": "merchant", "mdr_fee": 700, "platform_fee": 1000, "merchant_net": 98300 } } } }`;
	const errBody = `HTTP/1.1 409 Conflict
Content-Type: application/problem+json
Retry-After: 2

{ "type": "urn:erapay:error:IDEMPOTENCY_CONFLICT", "title": "Conflict", "status": 409,
  "detail": "Idempotency-Key was used with a different request", "instance": "/v1/payments",
  "code": "IDEMPOTENCY_CONFLICT", "request_id": "…", "retryable": false }`;

	const endpoints = [
		['POST', '/v1/payments', 'Buat pembayaran QRIS (Idempotency-Key wajib)'],
		['GET', '/v1/payments/{id}', 'Baca satu pembayaran (QR tersedia selama pending)'],
		['GET', '/v1/payments', 'Daftar: status, merchant_reference, from, to, limit, cursor'],
		['POST', '/v1/payments/{id}/inquiry', 'Cek status manual ke gateway'],
		['GET', '/v1/reports/summary', 'Ringkasan periode (maks 366 hari)'],
		['GET', '/v1/balance', 'Saldo: payable, pending, available, in_payout, on_hold'],
		['POST', '/v1/sandbox/payments/{id}/simulate', 'Simulasi paid | expired | failed (hanya key sandbox, jika diaktifkan)']
	];
	const errors = [
		['400', 'VALIDATION_ERROR', 'Body/parameter salah; field tak dikenal ditolak'],
		['401', 'UNAUTHORIZED', 'Key tidak ada atau salah'],
		['403', 'FORBIDDEN · MERCHANT_NOT_ACTIVE', 'Tidak punya izin / merchant belum aktif'],
		['404', 'PAYMENT_NOT_FOUND', 'Tidak ada atau milik merchant lain'],
		['409', 'IDEMPOTENCY_CONFLICT', 'Key sama dengan body berbeda, atau masih berjalan (retryable)'],
		['422', 'GATEWAY_REJECTED · …', 'Aturan bisnis menolak'],
		['429', 'RATE_LIMITED', 'Terlalu banyak percobaan'],
		['5xx', 'INTERNAL_ERROR · GATEWAY_TIMEOUT', 'retryable: ulangi dengan key yang sama']
	];
	const states = [
		['pending', 'QR terbit, menunggu pembayar'],
		['succeeded', 'Dibayar (final)'],
		['failed', 'Ditolak gateway (final)'],
		['expired', 'QR kedaluwarsa (final)'],
		['cancelled', 'Dibatalkan (final)'],
		['unknown', 'Gateway tidak menjawab pasti — bukan gagal; jangan buat pembayaran baru']
	];
	const toc = [
		['overview', 'Ringkasan'],
		['auth', 'Autentikasi'],
		['idem', 'Idempotency'],
		['create', 'Buat pembayaran'],
		['status', 'Status'],
		['endpoints', 'Daftar endpoint'],
		['webhook', 'Webhook'],
		['errors', 'Error'],
		['sandbox', 'Sandbox']
	];
	const features = [
		['REST + JSON', 'Resource berbasis path, metode HTTP standar, body JSON, kode status yang benar.'],
		['API key bertingkat', 'Key sandbox (epk_sbx_…) dan produksi (epk_live_…) terpisah; tidak berlaku lintas lingkungan.'],
		['Webhook HMAC', 'Setiap event ditandatangani HMAC-SHA256 dengan toleransi waktu 5 menit.'],
		['Idempotent', 'Retry aman: key sama + body sama selalu mengembalikan hasil pertama.']
	];
</script>

<svelte:head><title>EraPay API · Dokumentasi Developer</title></svelte:head>

{#snippet tabs(cur: Lang, set: (l: Lang) => void)}
	<div class="tabs" role="tablist">
		{#each LANGS as l (l)}
			<button type="button" role="tab" aria-selected={cur === l} class:on={cur === l} onclick={() => set(l)}>{l}</button>
		{/each}
	</div>
{/snippet}

{#snippet code(id: string, label: string, text: string, syn: Syn)}
	<div class="code">
		<div class="bar"><span>{label}</span><button type="button" onclick={() => copy(id, text)}>{copied === id ? 'Tersalin' : 'Salin'}</button></div>
		<pre><code>{@html highlight(text, syn)}</code></pre>
	</div>
{/snippet}

<div class="dev">
	<header class="top">
		<a class="brand" href="/"><Logo class="h-7" /><span>API</span></a>
		<span class="pill">Dokumentasi Developer</span>
		<span class="grow"></span>
		<code class="host">{BASE}</code>
		<a class="login" href="/login">Masuk</a>
	</header>

	<div class="wrap">
		<nav aria-label="Di halaman ini">
			<p>Di halaman ini</p>
			{#each toc as [id, label] (id)}<a href="/developers" onclick={(e) => goto(e, id)}>{label}</a>{/each}
		</nav>

		<main>
			<section id="overview">
				<span class="pill">REST API · JSON · HMAC-SHA256</span>
				<h1>EraPay API</h1>
				<p class="lead">Satu API untuk membuat pembayaran QRIS dan menerima hasilnya lewat webhook. Produk Anda memanggil <strong>EraPay saja</strong>; pemilihan gateway diurus server.</p>
				<div class="grid">
					{#each features as [t, d] (t)}<div class="feat"><b>{t}</b><span>{d}</span></div>{/each}
				</div>
				<p class="muted">Base URL: <code>{BASE}</code> · JSON UTF-8 · uang selalu integer rupiah · setiap respons memuat <code>X-Request-Id</code>.</p>
			</section>

			<section id="auth">
				<h2>Autentikasi</h2>
				<p>Buat key di dashboard → <a href="/dashboard/integrasi?tab=keys">Integrasi → API Keys</a>, lalu cukup beri nama key. Satu key sudah mencakup semua akses pembayaran (buat, baca, laporan, saldo) — tidak ada pilihan scope. Secret tampil sekali, simpan segera.</p>
				{@render code('auth', 'Header', 'Authorization: Bearer epk_sbx_<secret>', 'http')}
				<p class="muted">Uang keluar (payout, refund, rekening bank) tidak bisa dengan API key — hanya lewat sesi dashboard.</p>
			</section>

			<section id="idem">
				<h2>Idempotency</h2>
				<p>Kirim <code>Idempotency-Key</code> (8–128 karakter: huruf, angka, <code>. _ : -</code>) pada operasi yang mengubah uang.</p>
				<ul>
					<li>Key sama + body sama → hasil pertama diulang.</li>
					<li>Key sama + body beda → <code>409 IDEMPOTENCY_CONFLICT</code>.</li>
					<li>Timeout / jaringan putus → <strong>ulangi dengan key yang sama</strong>.</li>
				</ul>
			</section>

			<section id="create">
				<h2>Buat pembayaran</h2>
				<p><code>POST /v1/payments</code>. Body hanya boleh: <code>merchant_reference</code>, <code>amount</code>, <code>currency</code>, <code>payment_method</code>, <code>description</code>, <code>outlet_id</code>, <code>expires_at</code>. Fee, status, dan gateway ditentukan server.</p>
				{@render tabs(createLang, (l) => (createLang = l))}
				{@render code('create', createLang, create[createLang], SYN[createLang])}
				{@render code('created', 'Respons 201', created, 'json')}
				<p><code>qr_code.value</code> adalah payload QRIS mentah — render sebagai QR di aplikasi Anda. Respons <code>202</code> dengan <code>status: "unknown"</code> <strong>bukan gagal</strong>: jangan buat pembayaran baru; tunggu webhook atau baca ulang.</p>
			</section>

			<section id="status">
				<h2>Status</h2>
				<table>
					<tbody>{#each states as [s, d] (s)}<tr><td><code>{s}</code></td><td>{d}</td></tr>{/each}</tbody>
				</table>
				<p class="muted"><code>settlement_status</code> (<code>not_expected · expected · settled</code>) dan <code>refunded_amount</code> terpisah dari <code>status</code>. Tandai pesanan lunas hanya dari <code>status == "succeeded"</code>, bukan dari redirect pelanggan.</p>
			</section>

			<section id="endpoints">
				<h2>Daftar endpoint</h2>
				<div class="scroll">
					<table>
						<thead><tr><th>Metode</th><th>Path</th><th>Keterangan</th></tr></thead>
						<tbody>
							{#each endpoints as [m, p, d] (p + m)}
								<tr><td><span class="m {m.toLowerCase()}">{m}</span></td><td><code>{p}</code></td><td>{d}</td></tr>
							{/each}
						</tbody>
					</table>
				</div>
			</section>

			<section id="webhook">
				<h2>Webhook</h2>
				<p>Daftarkan URL HTTPS di <a href="/dashboard/integrasi?tab=webhooks">Integrasi → Webhook</a>; simpan secret <code>whsec_…</code>. Event: <code>payment.succeeded|failed|expired|cancelled</code>, <code>refund.*</code>, <code>payout.*</code>. Header: <code>X-EraPay-Signature</code>, <code>X-EraPay-Event-Id</code>, <code>X-EraPay-Delivery-Attempt</code>.</p>
				{@render code('event', 'Payload', event, 'json')}
				<p><code>X-EraPay-Signature: t=&lt;unix&gt;,v1=&lt;hex&gt;</code>, dengan <code>v1 = HMAC_SHA256(secret, "&lt;t&gt;." + raw_body)</code>. Hitung atas <strong>raw body</strong>, bandingkan constant-time, tolak bila <code>t</code> lebih dari 5 menit.</p>
				{@render tabs(hookLang, (l) => (hookLang = l))}
				{@render code('hook', `Verifikasi · ${hookLang}`, hook[hookLang], SYN[hookLang])}
				<ul>
					<li>Balas <strong>2xx</strong> cepat (timeout 10 dtk). Gagal diulang hingga 8 kali lalu dead-letter; kirim ulang manual dari dashboard.</li>
					<li><strong>At-least-once</strong>: simpan <code>id</code> event, abaikan duplikat. Urutan tidak dijamin; pakai <code>status</code> dan <code>final_at</code>.</li>
				</ul>
			</section>

			<section id="errors">
				<h2>Error</h2>
				<p>Error memakai <a href="https://www.rfc-editor.org/rfc/rfc9457" target="_blank" rel="noreferrer">RFC 9457</a> (<code>application/problem+json</code>). Cabangkan logika dari <code>code</code>, bukan dari <code>detail</code>. 429/503 membawa <code>Retry-After</code>; 201 membawa <code>Location</code>. Objek <code>error</code> bersarang (isi sama) masih dikirim untuk klien lama dan akan dihapus.</p>
				{@render code('err', 'Format', errBody, 'http')}
				<div class="scroll">
					<table>
						<tbody>{#each errors as [h, c, d] (h)}<tr><td><code>{h}</code></td><td><code>{c}</code></td><td>{d}</td></tr>{/each}</tbody>
					</table>
				</div>
			</section>

			<section id="sandbox">
				<h2>Sandbox</h2>
				<p>Pakai key <code>epk_sbx_…</code>. Payout di luar produksi adalah <em>dry run</em> — tidak ada transfer nyata. Ubah hasil pembayaran tanpa memindai QR:</p>
				{@render code('sim', 'curl', `curl -X POST ${BASE}/sandbox/payments/<id>/simulate \\\n  -H "Authorization: Bearer epk_sbx_<secret>" \\\n  -d '{"outcome":"paid"}'   # paid | expired | failed`, 'sh')}
			</section>
		</main>
	</div>
</div>

<style>
	.dev { --bg: #0b1020; --card: #111830; --line: rgba(255, 255, 255, 0.1); --fg: #e5e7eb; --mut: #94a3b8; --ac: #22d3ee; min-height: 100vh; background: var(--bg); color: var(--fg); font-size: 14px; line-height: 1.6; }
	.dev :global(a) { color: var(--ac); }
	.top { position: sticky; top: 0; z-index: 5; display: flex; align-items: center; gap: 12px; padding: 10px 20px; background: rgba(11, 16, 32, 0.92); border-bottom: 1px solid var(--line); backdrop-filter: blur(8px); }
	.top .grow { flex: 1; }
	.brand { display: flex; align-items: center; gap: 8px; font-weight: 800; text-decoration: none; color: var(--fg) !important; }
	.host { color: var(--mut); font-size: 12px; }
	.login { border: 1px solid var(--line); border-radius: 8px; padding: 4px 12px; text-decoration: none; font-weight: 700; }
	.pill { display: inline-block; border: 1px solid var(--line); border-radius: 999px; padding: 2px 10px; font-size: 11px; color: var(--mut); }
	.wrap { display: grid; grid-template-columns: 13rem minmax(0, 1fr); gap: 32px; max-width: 70rem; margin: 0 auto; padding: 24px 20px 64px; }
	nav { position: sticky; top: 64px; align-self: start; display: flex; flex-direction: column; gap: 2px; font-size: 13px; }
	nav p { margin: 0 0 6px; color: var(--mut); font-size: 11px; font-weight: 800; text-transform: uppercase; letter-spacing: 0.06em; }
	nav a { padding: 5px 10px; border-radius: 6px; color: var(--fg) !important; text-decoration: none; }
	nav a:hover { background: rgba(255, 255, 255, 0.07); }
	main { max-width: 46rem; }
	section { scroll-margin-top: 72px; margin-bottom: 40px; }
	h1 { margin: 10px 0 4px; font-size: 38px; line-height: 1.1; background: linear-gradient(90deg, #fff, var(--ac)); -webkit-background-clip: text; background-clip: text; color: transparent; }
	h2 { margin: 0 0 10px; padding-bottom: 6px; border-bottom: 1px dashed var(--line); font-size: 20px; }
	.lead { font-size: 16px; color: var(--mut); }
	.muted { color: var(--mut); }
	.grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(13rem, 1fr)); gap: 10px; margin: 16px 0; }
	.feat { display: flex; flex-direction: column; gap: 4px; padding: 12px; border: 1px solid var(--line); border-radius: 12px; background: var(--card); }
	.feat span { color: var(--mut); font-size: 12px; }
	code { font-family: ui-monospace, Menlo, Consolas, monospace; font-size: 0.9em; background: rgba(255, 255, 255, 0.07); padding: 1px 5px; border-radius: 5px; }
	.code { margin: 10px 0; overflow: hidden; border: 1px solid var(--line); border-radius: 12px; background: #070b16; }
	.code .bar { display: flex; justify-content: space-between; align-items: center; padding: 6px 12px; border-bottom: 1px solid var(--line); font-size: 11px; font-weight: 700; text-transform: uppercase; color: var(--mut); }
	.code button { border: 1px solid var(--line); border-radius: 6px; padding: 1px 8px; background: none; color: var(--fg); font-size: 11px; cursor: pointer; }
	.code pre { margin: 0; padding: 12px; overflow-x: auto; }
	.code code { background: none; padding: 0; font-size: 12px; }
	.tabs { display: flex; flex-wrap: wrap; gap: 4px; margin-top: 12px; }
	.tabs button { border: 1px solid var(--line); border-radius: 8px; padding: 3px 12px; background: none; color: var(--mut); font-weight: 700; cursor: pointer; }
	.tabs button.on { background: var(--ac); border-color: var(--ac); color: #001; }
	.scroll { overflow-x: auto; }
	table { width: 100%; border-collapse: collapse; font-size: 13px; }
	th { text-align: left; color: var(--mut); font-size: 11px; text-transform: uppercase; }
	td, th { padding: 7px 10px 7px 0; border-top: 1px solid var(--line); vertical-align: top; }
	thead th { border-top: 0; }
	.m { border-radius: 5px; padding: 1px 7px; font-size: 11px; font-weight: 800; }
	.code :global(.t-com) { color: #6b7a99; font-style: italic; }
	.code :global(.t-str) { color: #a5e075; }
	.code :global(.t-key) { color: #7fdbca; }
	.code :global(.t-num) { color: #f78c6c; }
	.code :global(.t-kw) { color: #c792ea; }
	.code :global(.t-fn) { color: #82aaff; }
	.code :global(.t-var) { color: #ffcb6b; }
	.code :global(.t-flag) { color: #ff9cac; }
	.code :global(.t-lit) { color: #f78c6c; }
	.m.get { background: rgba(34, 197, 94, 0.18); color: #4ade80; }
	.m.post { background: rgba(34, 211, 238, 0.18); color: var(--ac); }
	ul { padding-left: 20px; }
	@media (max-width: 860px) {
		.wrap { grid-template-columns: 1fr; padding: 16px; }
		nav { position: static; flex-direction: row; flex-wrap: wrap; }
		nav p, .host { display: none; }
	}
</style>
