<script lang="ts">
	import { withConfirm } from '../../../lib/ui/confirm';
	import Combobox from '../../../lib/components/Combobox.svelte';
	import StateBadge from '../../../lib/components/StateBadge.svelte';
	import { enhance } from '$app/forms';
	import { invalidateAll } from '$app/navigation';
	import { formatIDR } from '../../../lib/utils/money';
	import { API_HOST } from '../../../lib/utils/apiHost';
	import { getI18n } from '../../../lib/i18n/i18n.svelte';

	const i18n = getI18n();
	const { t } = i18n;
	let { data, form } = $props();
	let tab = $state<'keys' | 'webhooks' | 'qrisgate'>(data.tab as 'keys' | 'webhooks' | 'qrisgate');
	let copied = $state('');
	const qa = $derived(data.qgAccount);
	let qrisImg = $state('');
	// QR dibuat di browser dari QRIS statis yang tersimpan: persis yang dipakai QRISGate sebagai dasar QRIS dinamis.
	$effect(() => {
		const payload = qa?.qris_payload;
		if (!payload) {
			qrisImg = '';
			return;
		}
		import('qrcode').then((m) => m.default.toDataURL(payload, { width: 240, margin: 1, errorCorrectionLevel: 'M' })).then((u) => (qrisImg = u), () => (qrisImg = ''));
	});
	const qgState = $derived(
		qa?.activation_status === 'suspended' ? 'suspended' : qa?.ready ? (qa.activation_status === 'active' ? 'active' : 'pending') : qa && (qa.has_qris || qa.has_secret || qa.packages.length > 0) ? 'incomplete' : 'none'
	);
	const qgPill = $derived(
		({ active: 'bg-emerald-100 text-emerald-800', pending: 'bg-amber-100 text-amber-800', incomplete: 'bg-sky-100 text-sky-800', suspended: 'bg-rose-100 text-rose-800', none: 'bg-ink/10 text-ink' } as const)[qgState]
	);
	const qgDone = $derived([qa?.has_qris, qa?.packages.length, qa?.has_secret].filter(Boolean).length);
	// Urutan checklist tester = urutan syarat transaksi; [nama langkah dari Go, label, cara memperbaiki].
	const qgSteps = $derived([
		['qris', i18n.tx('qg.t.qris', 'QRIS statis tersimpan'), i18n.tx('qg.t.qris.fix', 'Simpan QRIS statis di langkah 1.')],
		['packages', i18n.tx('qg.t.packages', 'Daftar aplikasi terisi'), i18n.tx('qg.t.packages.fix', 'Isi nama paket di langkah 2.')],
		['secret', i18n.tx('qg.t.secret', 'Rahasia listener dibuat'), i18n.tx('qg.t.secret.fix', 'Buat rahasia listener di langkah 3.')],
		['signature', i18n.tx('qg.t.signature', 'Tanda tangan webhook valid'), i18n.tx('qg.t.signature.fix', 'Buat rahasia baru lalu tempel ulang di aplikasi Listener.')],
		['listener', i18n.tx('qg.t.listener', 'Aplikasi Listener terhubung'), i18n.tx('qg.t.listener.fix', 'Belum pernah terhubung. Pasang dan buka aplikasi Listener di HP.')],
		['activation', i18n.tx('qg.t.activation', 'Diaktifkan admin EraPay'), i18n.tx('qg.t.activation.fix', 'Hubungi ADMINISTRATOR untuk aktivasi.')]
	] as const);
	let qgTesting = $state(false);
	// Balasan JSON dirapikan; selain itu tampil apa adanya.
	const pretty = (b?: string) => {
		try {
			return JSON.stringify(JSON.parse(b ?? ''), null, 2);
		} catch {
			return b ?? '';
		}
	};
	let qgAct = $state<'events' | 'topups' | 'history'>('events');
	const qgHook = $derived((data.apiBase || API_HOST) + (qa?.webhook_path ?? ''));
	// Tautan setup untuk app Listener: mengisi URL, rahasia, dan paket sekaligus (rahasia hanya ada saat baru dibuat).
	const setupLink = (secret: string) =>
		`erapaylistener://setup?${new URLSearchParams({ url: qgHook, secret, packages: (qa?.packages ?? []).join('\n') })}`;
	type QGForm = {
		savedQris?: string;
		savedPackages?: boolean;
		newSecret?: string;
		accountError?: 'qris' | 'packages' | 'secret';
		unavailable?: boolean;
		qgTest?: { ok: boolean; steps: { name: string; ok: boolean; code?: string; message?: string }[] };
		qgTestError?: boolean;
		topupError?: boolean;
		sent?: boolean;
		sentQris?: boolean;
	};
	const qgForm = $derived(form as QGForm | null);
	// Top-up QRIS yang masih menunggu bayar: segarkan tiap 5 detik agar saldo naik begitu pembayaran masuk.
	const waiting = $derived(data.qgTopups.some((x) => x.method === 'qris' && x.status === 'requested'));
	// Habis mengajukan top-up, tampilkan daftar pengajuan (QR pembayarannya ada di sana).
	$effect(() => {
		if (qgForm?.sent || qgForm?.sentQris) qgAct = 'topups';
	});
	$effect(() => {
		if (!waiting) return;
		const id = setInterval(() => void invalidateAll(), 5000);
		return () => clearInterval(id);
	});
	let qrisText = $state('');
	let decodeFail = $state(false);
	let pkgText = $state('');
	$effect(() => {
		pkgText = data.qgAccount?.packages.join('\n') ?? '';
	});
	// Baca gambar QR di browser (tidak diunggah ke server); hasilnya hanya mengisi kolom teks untuk diperiksa.
	let pick = $state<{ name: string; url: string; ok: boolean } | null>(null);
	let dragging = $state(false);
	async function decodeImage(file: File | undefined) {
		decodeFail = false;
		if (!file || !file.type.startsWith('image/')) return;
		if (pick) URL.revokeObjectURL(pick.url);
		pick = { name: file.name, url: URL.createObjectURL(file), ok: false };
		try {
			const bmp = await createImageBitmap(file);
			const scale = Math.min(1, 1600 / Math.max(bmp.width, bmp.height));
			const c = document.createElement('canvas');
			c.width = Math.round(bmp.width * scale);
			c.height = Math.round(bmp.height * scale);
			const ctx = c.getContext('2d')!;
			ctx.drawImage(bmp, 0, 0, c.width, c.height);
			const img = ctx.getImageData(0, 0, c.width, c.height);
			const jsQR = (await import('jsqr')).default;
			const r = jsQR(img.data, img.width, img.height);
			if (r?.data) {
				qrisText = r.data;
				if (pick) pick.ok = true;
			} else decodeFail = true;
		} catch {
			decodeFail = true;
		}
	}
	const fmt = (iso: string | null) => (iso ? new Date(iso).toLocaleString(i18n.locale, { dateStyle: 'medium', timeStyle: 'short' }) : '—');
	const keyState = (k: { revoked_at: string | null; expires_at: string | null }) =>
		k.revoked_at ? 'revoked' : k.expires_at && new Date(k.expires_at) < new Date() ? 'expired' : 'active';
	const urlOf = (id: string) => data.endpoints?.find((e) => e.id === id)?.url ?? id.slice(0, 8);
	const filters = ['', 'pending', 'succeeded', 'dead', 'cancelled'] as const;
	const activeKeys = $derived((data.keys ?? []).filter((k) => keyState(k) === 'active').length);
	const activeHooks = $derived((data.endpoints ?? []).filter((e) => e.status === 'active').length);
	const failed = $derived((data.deliveries ?? []).filter((d) => d.status === 'dead').length);

	async function copy(id: string, text: string) {
		try {
			await navigator.clipboard.writeText(text);
			copied = id;
			setTimeout(() => (copied = ''), 1800);
		} catch {
			copied = '';
		}
	}

	const PAY = `${API_HOST}/v1/payments`;
	const snippets = {
		go: {
			label: 'Go',
			file: 'quickstart.go',
			code: `package main

import (
	"fmt"
	"io"
	"net/http"
	"strings"
)

func main() {
	body := strings.NewReader(\`{"merchant_reference":"INV-1001","amount":25000,"currency":"IDR"}\`)
	req, _ := http.NewRequest("POST", "${PAY}", body)
	req.Header.Set("Authorization", "Bearer epk_sbx_…")
	req.Header.Set("Idempotency-Key", "order-1001-v1")
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		panic(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	fmt.Println(res.Status, string(b))
}`
		},
		rust: {
			label: 'Rust',
			file: 'main.rs',
			code: `// Cargo.toml: reqwest = { version = "0.12", features = ["blocking", "json"] }, serde_json = "1"
fn main() -> Result<(), Box<dyn std::error::Error>> {
    let res = reqwest::blocking::Client::new()
        .post("${PAY}")
        .bearer_auth("epk_sbx_…")
        .header("Idempotency-Key", "order-1001-v1")
        .json(&serde_json::json!({
            "merchant_reference": "INV-1001",
            "amount": 25000,
            "currency": "IDR"
        }))
        .send()?;
    println!("{} {}", res.status(), res.text()?);
    Ok(())
}`
		},
		php: {
			label: 'PHP',
			file: 'quickstart.php',
			code: `<?php
$ch = curl_init('${PAY}');
curl_setopt_array($ch, [
    CURLOPT_POST => true,
    CURLOPT_RETURNTRANSFER => true,
    CURLOPT_HTTPHEADER => [
        'Authorization: Bearer epk_sbx_…',
        'Idempotency-Key: order-1001-v1',
        'Content-Type: application/json',
    ],
    CURLOPT_POSTFIELDS => json_encode([
        'merchant_reference' => 'INV-1001',
        'amount' => 25000,
        'currency' => 'IDR',
    ]),
]);
echo curl_exec($ch);`
		},
		js: {
			label: 'JavaScript',
			file: 'quickstart.mjs',
			code: `// Node 18+, Deno, Bun
const res = await fetch('${PAY}', {
  method: 'POST',
  headers: {
    Authorization: 'Bearer epk_sbx_…',
    'Idempotency-Key': 'order-1001-v1',
    'Content-Type': 'application/json'
  },
  body: JSON.stringify({ merchant_reference: 'INV-1001', amount: 25000, currency: 'IDR' })
});
console.log(res.status, await res.json());`
		},
		curl: {
			label: 'cURL',
			file: 'quickstart.sh',
			code: `curl -X POST ${PAY} \\
  -H "Authorization: Bearer epk_sbx_…" \\
  -H "Idempotency-Key: order-1001-v1" \\
  -H "Content-Type: application/json" \\
  -d '{"merchant_reference":"INV-1001","amount":25000,"currency":"IDR"}'`
		}
	};
	let lang = $state<keyof typeof snippets>('curl');
	const snip = $derived(snippets[lang]);
	const sig = `X-EraPay-Signature: t=<unix>,v1=<hex>
v1 = HMAC_SHA256(secret, "<t>." + raw_body)`;
</script>

<!-- header terminal -->
<section class="hero relative mb-5 overflow-hidden rounded-2xl border border-white/10 bg-[#0b1020] p-5 font-mono text-slate-200 shadow-lg sm:p-6">
	<div class="pointer-events-none absolute inset-0 opacity-[0.08]" style="background-image:linear-gradient(#fff 1px,transparent 1px),linear-gradient(90deg,#fff 1px,transparent 1px);background-size:28px 28px"></div>
	<div class="pointer-events-none absolute -right-20 -top-24 size-64 rounded-full bg-emerald-400/15 blur-3xl"></div>
	<div class="relative">
		<div class="flex items-center gap-1.5" aria-hidden="true"><span class="size-2.5 rounded-full bg-red-400/80"></span><span class="size-2.5 rounded-full bg-amber-300/80"></span><span class="size-2.5 rounded-full bg-emerald-400/80"></span><span class="ml-3 text-[11px] text-slate-500">erapay — integrasi</span></div>
		<h1 class="mt-4 text-2xl font-bold tracking-tight text-white sm:text-3xl"><span class="text-emerald-400">$</span> integrasi<span class="cursor">▍</span></h1>
		<p class="mt-2 text-[12px] leading-relaxed text-slate-400">{t('ig.intro')}</p>
		<dl class="mt-5 grid grid-cols-3 gap-2 text-[11px] sm:max-w-lg">
			<div class="rounded-lg border border-white/10 bg-white/5 px-3 py-2"><dt class="text-slate-500">api_keys.active</dt><dd class="mt-0.5 text-xl font-bold text-emerald-300">{data.canKeys ? activeKeys : '—'}</dd></div>
			<div class="rounded-lg border border-white/10 bg-white/5 px-3 py-2"><dt class="text-slate-500">endpoints.active</dt><dd class="mt-0.5 text-xl font-bold text-sky-300">{data.canHooks ? activeHooks : '—'}</dd></div>
			<div class="rounded-lg border border-white/10 bg-white/5 px-3 py-2"><dt class="text-slate-500">deliveries.dead</dt><dd class="mt-0.5 text-xl font-bold {failed ? 'text-rose-300' : 'text-slate-300'}">{data.canHooks ? failed : '—'}</dd></div>
		</dl>
	</div>
</section>

<!-- tab -->
<div class="mb-5 flex gap-1 border-b border-ink/10 font-mono text-xs font-bold" role="tablist">
	{#if data.canKeys}
		<button type="button" role="tab" aria-selected={tab === 'keys'} class="tab" class:on={tab === 'keys'} onclick={() => (tab = 'keys')}>{'{ }'} {t('ig.tabKeys')}</button>
	{/if}
	{#if data.canHooks}
		<button type="button" role="tab" aria-selected={tab === 'webhooks'} class="tab" class:on={tab === 'webhooks'} onclick={() => (tab = 'webhooks')}>↯ Webhook</button>
	{/if}
	{#if data.canQG}
		<button type="button" role="tab" aria-selected={tab === 'qrisgate'} class="tab" class:on={tab === 'qrisgate'} onclick={() => (tab = 'qrisgate')}>▦ QRISGate</button>
	{/if}
</div>

{#if form?.message}<p class="mb-4 text-xs font-semibold text-red-700" role="alert">{form.message}</p>{/if}

{#snippet secretBox(id: string, title: string, warn: string, secret: string)}
	<section class="mb-5 overflow-hidden rounded-xl border border-amber-400/60 bg-[#0b1020] font-mono text-slate-200 shadow-md" role="status">
		<div class="flex flex-wrap items-center justify-between gap-2 border-b border-white/10 bg-amber-400/10 px-4 py-2.5">
			<h2 class="text-xs font-bold text-amber-300">⚠ {title}</h2>
			<button type="button" class="rounded-md border border-white/20 px-2.5 py-1 text-[11px] font-bold hover:bg-white/10" onclick={() => copy(id, secret)}>{copied === id ? t('keys.copied') : t('keys.copy')}</button>
		</div>
		<code class="block px-4 py-3 text-[12px] break-all text-emerald-300 select-all">{secret}</code>
		<p class="border-t border-white/10 px-4 py-2 text-[11px] text-slate-400">{warn}</p>
	</section>
{/snippet}

{#if tab === 'keys' && data.canKeys}
	<p class="muted mb-4 text-xs">{t('keys.note')}</p>
	{#if form?.hmacSecret}
		{@render secretBox('hmac', i18n.tx('keys.hmac.copyNow', 'Salin secret HMAC sekarang'), `${i18n.tx('keys.hmac.copyWarn', 'Secret ini tidak ditampilkan lagi. Isi header X-Api-Key dengan')} ${form.hmacSecret.key_ref}`, form.hmacSecret.hmac_secret)}
	{/if}
	{#if form?.createdKey}
		{@render secretBox('key', t('keys.copyNow'), `${t('keys.copyWarn')} · ${t('keys.meta', { env: i18n.tx(`env.${form.createdKey.environment}`, form.createdKey.environment), scopes: form.createdKey.scopes.join(', ') })}`, form.createdKey.secret)}
	{/if}

	<div class="mb-5 grid gap-4 lg:grid-cols-[minmax(0,26rem)_1fr]">
		<form method="POST" action="?/keyCreate" class="card space-y-4 p-5" use:enhance>
			<h2 class="font-mono text-sm font-bold">+ {t('keys.create')}</h2>
			<div>
				<label class="lbl mb-1.5" for="name">{t('keys.name')}</label>
				<input id="name" class="inp font-mono" name="name" maxlength="80" required placeholder={t('keys.namePh')} value={form?.name ?? ''} />
			</div>
			<button type="submit" class="btn btn-red">{t('keys.createBtn')}</button>
		</form>

		<div class="flex min-w-0 flex-col overflow-hidden rounded-xl border border-white/10 bg-[#0b1020] font-mono text-[11px] text-slate-300 shadow-sm">
			<div class="flex flex-wrap items-center gap-1 border-b border-white/10 px-2 py-1.5" role="tablist" aria-label="Bahasa">
				{#each Object.entries(snippets) as [k, s] (k)}
					<button type="button" role="tab" aria-selected={lang === k} class="rounded px-2.5 py-1 font-bold {lang === k ? 'bg-white/10 text-emerald-300' : 'text-slate-500 hover:text-slate-200'}" onclick={() => (lang = k as keyof typeof snippets)}>{s.label}</button>
				{/each}
			</div>
			<div class="flex items-center justify-between border-b border-white/10 px-4 py-1.5 text-slate-500"><span>{snip.file}</span>
				<button type="button" class="rounded px-2 py-0.5 font-bold text-slate-300 hover:bg-white/10" onclick={() => copy('snip', snip.code)}>{copied === 'snip' ? t('keys.copied') : t('keys.copy')}</button></div>
			<pre class="max-h-80 flex-1 overflow-auto p-4 leading-relaxed"><code>{snip.code}</code></pre>
			<p class="border-t border-white/10 px-4 py-2 text-slate-500">{t('ig.idemNote')}</p>
		</div>
	</div>

	<div class="card overflow-hidden">
		<div class="p-5"><h2 class="font-mono text-sm font-bold">{t('keys.list')}</h2></div>
		{#if data.keys === null}
			<p class="px-5 pb-5 text-xs font-semibold text-red-700" role="alert">{t('keys.loadFail')}</p>
		{:else if data.keys.length === 0}
			<p class="muted px-5 pb-5 font-mono text-xs">{t('keys.none')}</p>
		{:else}
			<div class="overflow-x-auto">
				<table>
					<thead><tr><th>{t('keys.col.name')}</th><th>{t('keys.col.key')}</th><th>{t('keys.col.scopes')}</th><th>{t('keys.col.status')}</th><th>{t('keys.col.lastUsed')}</th><th></th></tr></thead>
					<tbody>
						{#each data.keys as k (k.id)}
							<tr>
								<td class="font-bold">{k.name}</td>
								<td><code class="rounded bg-ink/5 px-1.5 py-0.5">epk_{k.environment === 'production' ? 'prd' : 'sbx'}_{k.prefix}_…</code></td>
								<td>{#each k.scopes as sc (sc)}<code class="mr-1 rounded bg-sky-500/10 px-1.5 py-0.5 text-[10px] text-sky-700">{sc}</code>{/each}</td>
								<td><span class="pill {keyState(k) === 'active' ? 'bg-emerald-100 text-emerald-800' : keyState(k) === 'revoked' ? 'bg-rose-100 text-rose-800' : 'bg-ink/10 text-ink'}">{t(`keys.st.${keyState(k)}` as const)}</span></td>
								<td class="muted">{fmt(k.last_used_at)}</td>
								<td>
									<div class="flex flex-wrap items-center gap-2">
										{#if keyState(k) === 'active'}
											<form method="POST" action="?/keyRotate" use:enhance class="flex items-center gap-2">
												<input type="hidden" name="id" value={k.id} />
												<div class="muted flex items-center gap-1 text-[11px]"><span>{t('keys.grace')}</span>
													<Combobox id={`grace-${k.id}`} name="grace" class="w-28" value="3600" options={[{ value: '0', label: '0' }, { value: '3600', label: t('keys.grace.1h') }, { value: '86400', label: t('keys.grace.24h') }]} />
												</div>
												<button type="submit" class="btn btn-light">{t('keys.rotate')}</button>
											</form>
										{/if}
										<form method="POST" action="?/keyDelete" use:enhance={withConfirm({ variant: 'danger', title: 'Hapus key', successMessage: 'Key dihapus.', confirmText: 'Ya, hapus', message: `Hapus permanen key "${k.name}"?${keyState(k) === 'active' ? ' Aplikasi yang memakainya langsung berhenti bekerja.' : ''} Tindakan ini tidak bisa dibatalkan.` })}>
											<input type="hidden" name="id" value={k.id} />
											<button type="submit" class="btn btn-danger">Hapus</button>
										</form>
									</div>
								</td>
							</tr>
							{#if keyState(k) === 'active'}
								<tr>
									<td colspan="6" class="!pt-0">
										<details class="rounded-lg border border-ink/10 px-3 py-2 text-xs">
											<summary class="cursor-pointer font-bold">{i18n.tx('keys.sec', 'Keamanan')}
												<span class="muted font-normal">· {k.hmac_mode === 'bearer' ? 'Bearer' : k.hmac_mode === 'hmac_optional' ? 'HMAC opsional' : 'HMAC wajib'} · {k.ip_allowlist.length ? `${k.ip_allowlist.length} IP` : i18n.tx('keys.sec.anyIp', 'semua IP')}{k.last_ip ? ` · IP terakhir ${k.last_ip}` : ''}{k.key_type === 'ecosystem' ? ' · ekosistem' : ''}</span></summary>
											<div class="mt-3 grid gap-4 lg:grid-cols-2">
												<form method="POST" action="?/keyAllowlist" use:enhance class="space-y-2">
													<input type="hidden" name="id" value={k.id} />
													<label class="lbl" for={`ip-${k.id}`}>{i18n.tx('keys.sec.allow', 'Allowlist IP / CIDR (satu per baris; kosong = semua IP)')}</label>
													<textarea id={`ip-${k.id}`} name="cidrs" rows="3" class="inp font-mono" placeholder={'203.0.113.10\n198.51.100.0/24'}>{k.ip_allowlist.join('\n')}</textarea>
													<p class="muted text-[11px]">{i18n.tx('keys.sec.allowNote', 'Berguna untuk server ber-IP tetap. Pastikan IP Anda benar: permintaan dari IP lain ditolak (403).')}</p>
													<button type="submit" class="btn btn-light">{i18n.tx('keys.sec.save', 'Simpan allowlist')}</button>
												</form>
												<div class="space-y-3">
													<form method="POST" action="?/keyHmacMode" use:enhance class="space-y-2">
														<input type="hidden" name="id" value={k.id} />
														<label class="lbl" for={`mode-${k.id}`}>{i18n.tx('keys.sec.mode', 'Tanda tangan HMAC per request')}</label>
														<div class="flex items-center gap-2">
															<Combobox id={`mode-${k.id}`} name="mode" class="w-48" value={k.hmac_mode} options={[{ value: 'bearer', label: 'Bearer saja (bawaan)' }, { value: 'hmac_optional', label: 'HMAC opsional' }, { value: 'hmac_required', label: 'HMAC wajib' }]} />
															<button type="submit" class="btn btn-light">{i18n.tx('keys.sec.apply', 'Terapkan')}</button>
														</div>
													</form>
													<form method="POST" action="?/keyHmacSecret" use:enhance={withConfirm({ variant: 'warning', title: 'Secret HMAC', successMessage: 'Secret HMAC dibuat.', confirmText: 'Ya, buat', message: k.hmac_configured ? 'Secret lama berhenti berlaku. Klien yang menandatangani harus memakai secret baru.' : 'Membuat secret HMAC untuk key ini. Secret hanya tampil sekali.' })}>
														<input type="hidden" name="id" value={k.id} />
														<button type="submit" class="btn btn-light">{k.hmac_configured ? i18n.tx('keys.sec.rotate', 'Putar secret HMAC') : i18n.tx('keys.sec.create', 'Buat secret HMAC')}</button>
													</form>
												</div>
											</div>
										</details>
									</td>
								</tr>
							{/if}
						{/each}
					</tbody>
				</table>
			</div>
		{/if}
	</div>
{/if}

{#if tab === 'webhooks' && data.canHooks}
	<p class="muted mb-4 text-xs">{t('wh.note')}</p>
	{#if form?.createdHook?.secret}
		{@render secretBox('hook', t('wh.secretNow'), t('wh.secretWarn'), form.createdHook.secret)}
	{/if}

	<div class="mb-5 grid gap-4 lg:grid-cols-[minmax(0,26rem)_1fr]">
		<form method="POST" action="?/hookCreate" class="card space-y-4 p-5" use:enhance>
			<h2 class="font-mono text-sm font-bold">+ {t('wh.add')}</h2>
			<div>
				<label class="lbl mb-1.5" for="url">{t('wh.url')}</label>
				<input id="url" class="inp font-mono" name="url" type="url" inputmode="url" placeholder="https://toko.example/erapay/webhook" required />
			</div>
			<button type="submit" class="btn btn-red">{t('wh.add')}</button>
		</form>

		<div class="overflow-hidden rounded-xl border border-white/10 bg-[#0b1020] font-mono text-[11px] text-slate-300 shadow-sm">
			<div class="flex items-center justify-between border-b border-white/10 px-4 py-2 text-slate-500"><span>verifikasi-tanda-tangan</span>
				<button type="button" class="rounded px-2 py-0.5 font-bold text-slate-300 hover:bg-white/10" onclick={() => copy('sig', sig)}>{copied === 'sig' ? t('keys.copied') : t('keys.copy')}</button></div>
			<pre class="overflow-x-auto p-4 leading-relaxed"><code>{sig}</code></pre>
			<p class="border-t border-white/10 px-4 py-2 text-slate-500">{t('ig.sigNote')}</p>
		</div>
	</div>

	{#if form?.hookTest}
		{@const r = form.hookTest}
		<p class="mb-4 text-xs font-semibold {r.ok ? 'text-emerald-700' : 'text-red-700'}" role="status">
			{#if r.ok}{t('wh.test.ok', { status: String(r.http_status), ms: String(r.latency_ms) })}
			{:else if r.http_status === 401 || r.http_status === 403}{t('wh.test.badSig', { status: String(r.http_status) })}
			{:else}{t('wh.test.fail', { reason: r.error ?? '' })}{/if}
		</p>
		{#if r.http_status}
			<div class="mb-4 overflow-hidden rounded-xl border border-white/10 bg-[#0b1020] font-mono text-[11px] text-slate-300 shadow-sm">
				<div class="flex flex-wrap items-center gap-x-3 gap-y-1 border-b border-white/10 px-4 py-2 text-slate-500">
					<span>{i18n.tx('wh.reply', 'balasan penerima')}</span>
					<span class="font-bold {r.ok ? 'text-emerald-300' : 'text-rose-300'}">HTTP {r.http_status}</span>
					<span>{r.latency_ms} ms</span>
					{#if r.content_type}<span>{r.content_type}</span>{/if}
					<span class="min-w-0 truncate">{urlOf(r.id)}</span>
				</div>
				<pre class="max-h-60 overflow-auto p-4 leading-relaxed break-all whitespace-pre-wrap"><code>{pretty(r.body) || i18n.tx('wh.reply.empty', '(isi balasan kosong)')}</code></pre>
			</div>
		{/if}
	{/if}

	<div class="card mb-5 overflow-hidden">
		<div class="p-5"><h2 class="font-mono text-sm font-bold">{t('wh.endpoints')}</h2></div>
		{#if data.endpoints === null}
			<p class="px-5 pb-5 text-xs font-semibold text-red-700" role="alert">{t('c.loadFail')}</p>
		{:else if data.endpoints.length === 0}
			<p class="muted px-5 pb-5 font-mono text-xs">{t('wh.none')}</p>
		{:else}
			<div class="overflow-x-auto">
				<table>
					<thead><tr><th>URL</th><th>{t('wh.hint')}</th><th>{t('c.status')}</th><th>{t('c.created')}</th><th></th></tr></thead>
					<tbody>
						{#each data.endpoints as e (e.id)}
							<tr>
								<td class="font-mono font-bold">{e.url}</td>
								<td><code>…{e.secret_hint}</code></td>
								<td><StateBadge kind="wh" value={e.status} /></td>
								<td class="muted">{fmt(e.created_at)}</td>
								<td>
									{#if e.status === 'active'}
										<div class="flex gap-2">
											<form method="POST" action="?/hookTest" use:enhance><input type="hidden" name="id" value={e.id} /><button type="submit" class="btn btn-light">{t('wh.test')}</button></form>
												<form method="POST" action="?/hookRotate" use:enhance={withConfirm({ variant: 'warning', title: 'Rotasi secret', successMessage: 'Secret berhasil dirotasi.', confirmText: 'Ya, rotasi', message: t('wh.rotateConfirm') })}>
												<input type="hidden" name="id" value={e.id} />
												<button type="submit" class="btn btn-light">{t('wh.rotate')}</button>
											</form>
											<form method="POST" action="?/hookDisable" use:enhance={withConfirm({ variant: 'danger', title: 'Nonaktifkan endpoint', successMessage: 'Endpoint dinonaktifkan.', confirmText: 'Ya, nonaktifkan', message: t('wh.disableConfirm') })}>
												<input type="hidden" name="id" value={e.id} />
												<button type="submit" class="btn btn-danger">{t('wh.disable')}</button>
											</form>
										</div>
									{/if}
								</td>
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
		{/if}
	</div>

	<div class="card overflow-hidden">
		<div class="flex flex-wrap items-center justify-between gap-3 p-5">
			<h2 class="font-mono text-sm font-bold">{t('wh.deliveries')}</h2>
			<nav class="flex flex-wrap gap-1.5" aria-label={t('fin.filter')}>
				{#each filters as s (s)}
					<a href={s ? `?tab=webhooks&status=${s}` : '?tab=webhooks'} aria-current={data.status === s ? 'true' : undefined} class="rounded-full border border-ink/10 px-3 py-1 text-[11px] font-bold hover:bg-ink/5 aria-[current=true]:bg-merah aria-[current=true]:text-white">{s ? t(`wh.d.${s}` as const) : t('wh.all')}</a>
				{/each}
			</nav>
		</div>
		{#if data.deliveries === null}
			<p class="px-5 pb-5 text-xs font-semibold text-red-700" role="alert">{t('c.loadFail')}</p>
		{:else if data.deliveries.length === 0}
			<p class="muted px-5 pb-5 font-mono text-xs">{t('wh.dnone')}</p>
		{:else}
			<div class="overflow-x-auto">
				<table>
					<thead><tr><th>{t('c.created')}</th><th>{t('wh.event')}</th><th>URL</th><th>{t('c.status')}</th><th>{t('wh.attempts')}</th><th>{t('wh.http')}</th><th>{t('wh.error')}</th><th></th></tr></thead>
					<tbody>
						{#each data.deliveries as d (d.id)}
							<tr>
								<td class="muted">{fmt(d.created_at)}</td>
								<td class="font-mono font-bold">{d.event_type}{#if d.redelivery_of}<span class="muted ml-1 font-normal">↻</span>{/if}</td>
								<td class="max-w-56 truncate font-mono" title={urlOf(d.endpoint_id)}>{urlOf(d.endpoint_id)}</td>
								<td>
									<StateBadge kind="wd" value={d.status} />
									{#if d.next_attempt_at}<div class="muted mt-1 text-[10px]">{t('wh.next')}: {fmt(d.next_attempt_at)}</div>{/if}
								</td>
								<td>{d.attempts}</td>
								<td><code>{d.last_http_status ?? '—'}</code></td>
								<td class="muted">{d.last_error ?? '—'}</td>
								<td>
									{#if d.status !== 'pending'}
										<form method="POST" action="?/hookRedeliver" use:enhance>
											<input type="hidden" name="id" value={d.id} />
											<button type="submit" class="btn btn-light">{t('wh.redeliver')}</button>
										</form>
									{/if}
								</td>
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
		{/if}
	</div>
{/if}

{#if tab === 'qrisgate' && data.canQG && !data.qgAccount}
	<p class="mb-5 rounded-xl border border-emas/60 bg-emas/10 px-4 py-3 text-xs font-semibold" role="note">💬 {t('qg.contact')}</p>
{/if}

{#snippet stepHead(n: number, title: string, ok: boolean)}
	<div class="mb-1.5 flex items-center gap-2">
		<span class="grid size-6 shrink-0 place-items-center rounded-md text-[11px] font-bold {ok ? 'bg-emerald-600 text-white' : 'bg-ink/10'}">{ok ? '✓' : n}</span>
		<h2 class="text-sm font-bold">{title}</h2>
	</div>
{/snippet}

{#if tab === 'qrisgate' && data.qgAccount}
	{#if qgForm?.newSecret}
		{@render secretBox('qgsecret', t('qg.sec.created'), t('qg.sec.warn'), qgForm.newSecret)}
		<p class="mb-5 -mt-3 text-xs">
			<button type="button" class="btn btn-light" onclick={() => copy('qglink', setupLink(qgForm.newSecret!))}>
				{copied === 'qglink' ? t('keys.copied') : i18n.tx('qg.setupLink', 'Salin tautan setup untuk HP')}
			</button>
			<span class="muted ml-2">{i18n.tx('qg.setupLink.hint', 'Kirim ke HP, lalu di aplikasi Listener tekan "Tempel tautan setup dari EraPay". URL, rahasia, dan paket terisi otomatis.')}</span>
		</p>
	{/if}

	<!-- Ringkasan: status, saldo, kemajuan penyiapan -->
	<section class="card mb-4 p-5" role="status">
		<div class="flex flex-wrap items-start justify-between gap-4">
			<div class="min-w-0 flex-1">
				<div class="flex flex-wrap items-center gap-2">
					<span class="pill {qgPill}">{t(`qg.acc.${qgState}` as const)}</span>
					<span class="muted text-[11px] font-semibold">{data.qgFee > 0 ? t('qg.fee.some').replace('{amount}', formatIDR(data.qgFee)) : t('qg.fee.zero')}</span>
				</div>
				<p class="muted mt-2 text-xs">{t(`qg.acc.${qgState}.note` as const)}</p>
			</div>
			<dl class="grid w-full grid-cols-3 gap-2 sm:w-auto">
				<div class="rounded-lg bg-ink/5 px-3 py-2"><dt class="muted text-[10px] font-bold uppercase">{t('qg.bal.title')}</dt><dd class="mt-0.5 text-sm font-extrabold {data.qgBalance < 0 ? 'text-red-700' : ''}">{formatIDR(data.qgBalance)}</dd></div>
				<div class="rounded-lg bg-ink/5 px-3 py-2"><dt class="muted text-[10px] font-bold uppercase">{i18n.tx('qg.setup', 'Penyiapan')}</dt><dd class="mt-0.5 text-sm font-extrabold">{qgDone}/3</dd></div>
				<div class="rounded-lg bg-ink/5 px-3 py-2"><dt class="muted text-[10px] font-bold uppercase">{i18n.tx('qg.amount', 'Nominal')}</dt><dd class="mt-0.5 text-sm font-extrabold">{qa?.exact_amount ? i18n.tx('qg.amount.exact', 'Persis') : i18n.tx('qg.amount.unique', '+ kode unik')}</dd></div>
			</dl>
		</div>
		<details class="mt-4 border-t border-ink/10 pt-3 text-xs">
			<summary class="cursor-pointer font-bold">{t('qg.how.title')} · {t('qg.diff.title')}</summary>
			<p class="muted mt-2">{t('qg.acc.help')}</p>
			<div class="mt-3 grid gap-4 md:grid-cols-2">
				<ol class="list-decimal space-y-1 pl-5"><li>{t('qg.how.1')}</li><li>{t('qg.how.2')}</li><li>{t('qg.how.3')}</li></ol>
				<ul class="list-disc space-y-1 pl-5"><li>{t('qg.diff.1')}</li><li>{t('qg.diff.2')}</li><li>{t('qg.diff.3')}</li></ul>
			</div>
			<p class="muted mt-3"><b>{t('qg.exact.title')}:</b> {t('qg.exact.helpTenant')}</p>
		</details>
		<p class="mt-3 text-[11px] font-semibold">💬 {t('qg.contact')}</p>
	</section>

	<!-- Tiga langkah penyiapan -->
	<div class="mb-4 grid gap-4 lg:grid-cols-3">
		<section class="card flex flex-col p-4">
			{@render stepHead(1, t('qg.s1.title'), !!qa?.has_qris)}
			<p class="muted mb-3 text-xs">{t('qg.s1.help')}</p>
			{#if qa?.has_qris}
				<div class="mb-3 flex items-center gap-3 rounded-lg bg-ink/5 p-2">
					{#if qrisImg}<img src={qrisImg} alt={i18n.tx('qg.s1.current', 'QRIS statis yang dipakai QRISGate')} width="88" height="88" class="shrink-0 rounded bg-white" />{/if}
					<div class="min-w-0 text-xs">
						<p class="font-semibold text-emerald-700">✓ {t('qg.s1.saved')}</p>
						<p class="truncate font-bold">{qa.qris_name}</p>
						<p class="muted mt-1 text-[10px]">{i18n.tx('qg.s1.refresh', 'Habis ganti di ARUS Mobile? Muat ulang halaman ini.')}</p>
					</div>
				</div>
			{/if}
			{#if data.canEditQG}
				<form method="POST" action="?/qgQris" use:enhance autocomplete="off" class="mt-auto grid gap-2">
					<span class="lbl">{t('qg.s1.image')}</span>
					<label
						for="ig-qg-img"
						class="group flex cursor-pointer items-center gap-3 rounded-xl border-2 border-dashed p-3 transition focus-within:ring-2 focus-within:ring-emas/60 {dragging ? 'border-merah bg-merah/5' : decodeFail ? 'border-red-500/50 bg-red-500/5' : pick?.ok ? 'border-emerald-500/50 bg-emerald-500/5' : 'border-ink/20 hover:border-merah/60 hover:bg-ink/5'}"
						ondragover={(e) => { e.preventDefault(); dragging = true; }}
						ondragleave={() => (dragging = false)}
						ondrop={(e) => { e.preventDefault(); dragging = false; decodeImage(e.dataTransfer?.files[0]); }}
					>
						{#if pick}
							<img src={pick.url} alt="" class="size-14 shrink-0 rounded-lg bg-white object-contain" />
						{:else}
							<span class="grid size-14 shrink-0 place-items-center rounded-lg bg-merah/10 text-merah transition group-hover:scale-105" aria-hidden="true">
								<svg class="size-6" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" viewBox="0 0 24 24"><path d="M3 7V5a2 2 0 0 1 2-2h2M17 3h2a2 2 0 0 1 2 2v2M21 17v2a2 2 0 0 1-2 2h-2M7 21H5a2 2 0 0 1-2-2v-2"/><path d="M12 8v8m-4-4 4-4 4 4"/></svg>
							</span>
						{/if}
						<span class="min-w-0 text-xs">
							{#if pick}
								<span class="block truncate font-bold">{pick.name}</span>
								<span class="block font-semibold {pick.ok ? 'text-emerald-700' : decodeFail ? 'text-red-700' : 'muted'}">{pick.ok ? i18n.tx('qg.s1.read', '✓ QR terbaca, teks terisi di bawah') : decodeFail ? t('qg.s1.decodeFail') : '…'}</span>
								<span class="muted block text-[10px]">{i18n.tx('qg.s1.change', 'Klik untuk ganti gambar')}</span>
							{:else}
								<span class="block font-bold">{i18n.tx('qg.s1.drop', 'Klik atau seret gambar QRIS ke sini')}</span>
								<span class="muted block text-[10px]">{i18n.tx('qg.s1.dropHint', 'PNG/JPG. Dibaca di browser, tidak dikirim ke server.')}</span>
							{/if}
						</span>
						<input id="ig-qg-img" type="file" accept="image/*" onchange={(e) => decodeImage(e.currentTarget.files?.[0])} class="sr-only" />
					</label>
					<label class="lbl" for="ig-qg-qris">{t('qg.s1.text')}</label>
					<textarea id="ig-qg-qris" name="payload" bind:value={qrisText} required rows="3" maxlength="1024" placeholder="000201010211…" class="inp w-full font-mono text-[11px]"></textarea>
					<div><button class="btn btn-red">{t('qg.s1.save')}</button></div>
				</form>
				{#if qgForm?.accountError === 'qris'}<p class="mt-2 text-xs font-semibold text-red-700" role="alert">{qgForm.unavailable ? t('qg.acc.unavailable') : t('qg.s1.invalid')}</p>{/if}
				{#if qgForm?.savedQris}<p class="mt-2 text-xs font-semibold text-emerald-700" role="status">{t('qg.acc.saved')}</p>{/if}
			{/if}
		</section>

		<section class="card flex flex-col p-4">
			{@render stepHead(2, t('qg.s2.title'), !!qa?.packages.length)}
			<p class="muted mb-3 text-xs">{t('qg.s2.help')}</p>
			{#if data.canEditQG}
				<form method="POST" action="?/qgPackages" use:enhance autocomplete="off" class="grid flex-1 grid-rows-[1fr_auto] gap-2">
					<textarea name="packages" bind:value={pkgText} required rows="4" aria-label={t('qg.s2.title')} placeholder={'com.gojek.app\nid.dana'} class="inp h-full min-h-24 w-full resize-none font-mono text-[11px]"></textarea>
					<div><button class="btn btn-red">{t('qg.s2.save')}</button></div>
				</form>
				{#if qgForm?.accountError === 'packages'}<p class="mt-2 text-xs font-semibold text-red-700" role="alert">{qgForm.unavailable ? t('qg.acc.unavailable') : t('qg.s2.invalid')}</p>{/if}
				{#if qgForm?.savedPackages}<p class="mt-2 text-xs font-semibold text-emerald-700" role="status">{t('qg.acc.saved')}</p>{/if}
			{:else if qa?.packages.length}
				<p class="font-mono text-[11px]">{qa.packages.join(', ')}</p>
			{/if}
		</section>

		<section class="card flex flex-col p-4">
			{@render stepHead(3, t('qg.s3.title'), !!qa?.has_secret)}
			<p class="muted mb-3 text-xs">{t('qg.s3.help')}</p>
			<p class="lbl mb-1">{t('qg.acc.hook')}</p>
			<div class="mb-3 flex items-center gap-2">
				<code class="block min-w-0 flex-1 truncate rounded bg-ink/5 p-2 text-[11px]" title={qgHook}>{qgHook}</code>
				<button type="button" class="btn btn-light" onclick={() => copy('qghook', qgHook)}>{copied === 'qghook' ? t('keys.copied') : t('keys.copy')}</button>
			</div>
			{#if qa?.has_secret}<p class="mb-2 text-xs">{t('qg.s3.secret')}: <span class="font-mono font-semibold">{qa.secret_hint}</span></p>{/if}
			{#if data.canEditQG}
				<form method="POST" action="?/qgSecret" use:enhance>
					<button class="btn btn-red" title={t('qg.s3.note')}>{qa?.has_secret ? i18n.tx('qg.s3.rotateShort', 'Rahasia baru') : t('qg.s3.create')}</button>
				</form>
				<p class="muted mt-1 text-[11px]">{t('qg.s3.note')}{qa?.has_secret ? ' ' + i18n.tx('qg.s3.rotateNote', 'Rahasia baru membuat yang lama berhenti berlaku.') : ''}</p>
				{#if qgForm?.accountError === 'secret'}<p class="mt-2 text-xs font-semibold text-red-700" role="alert">{qgForm.unavailable ? t('qg.acc.unavailable') : t('qg.s2.invalid')}</p>{/if}
			{/if}
			{#if data.qgListener}
				<div class="mt-auto border-t border-ink/10 pt-3">
					{#if data.qgListener.available && data.qgListener.release}
						{@const rel = data.qgListener.release}
						<div class="mt-1 flex flex-wrap items-center justify-between gap-2">
							<div class="text-xs">
								<p class="font-bold">{t('qg.apk.title')}</p>
								<p class="muted text-[11px]">v{rel.version_name} · {(rel.size_bytes / 1048576).toFixed(1)} MB · {fmt(rel.created_at)}</p>
							</div>
							<a href="/dashboard/qrisgate/apk" download class="btn btn-light">⬇ {t('qg.apk.download')}</a>
						</div>
						<details class="mt-2 text-xs">
							<summary class="cursor-pointer font-semibold">{i18n.tx('qg.apk.steps', 'Cara pasang')}</summary>
							<p class="muted mt-1">{t('qg.apk.help')}</p>
							{#if rel.note}<p class="muted mt-1">{rel.note}</p>{/if}
							<ol class="muted mt-2 list-decimal space-y-1 pl-5"><li>{t('qg.apk.s1')}</li><li>{t('qg.apk.s2')}</li><li>{t('qg.apk.s3')}</li><li>{t('qg.apk.s4')}</li></ol>
							<p class="mt-2 font-mono text-[10px] break-all opacity-60">sha256 {rel.sha256}</p>
						</details>
					{:else}
						<p class="muted mt-1 text-xs">{t('qg.apk.none')}</p>
					{/if}
				</div>
			{/if}
		</section>
	</div>

	<!-- Tester: checklist semua syarat transaksi (sama dengan tester platform) -->
	{#if data.canEditQG}
		<section class="card mb-4 p-4">
			<div class="flex flex-wrap items-center justify-between gap-3">
				<div class="min-w-0 flex-1">
					<h2 class="text-sm font-bold">{i18n.tx('qg.tester', 'Tester QRISGate')}</h2>
					<p class="muted text-xs">{i18n.tx('qg.tester.help', 'Cek semua syarat sebelum menerima transaksi: QRIS, aplikasi, rahasia, tanda tangan webhook, Listener di HP, dan aktivasi. Tidak ada data yang berubah.')}</p>
				</div>
				<form method="POST" action="?/qgTest" use:enhance={() => { qgTesting = true; return async ({ update }) => { await update(); qgTesting = false; }; }}>
					<button class="btn btn-red" disabled={qgTesting}>{qgTesting ? i18n.tx('qg.tester.running', 'Menguji…') : i18n.tx('qg.tester.run', '▶ Jalankan tes')}</button>
				</form>
			</div>
			<ul class="mt-3 grid gap-2 sm:grid-cols-2 lg:grid-cols-3" aria-live="polite">
				{#each qgSteps as [name, label, fix] (name)}
					{@const r = qgForm?.qgTest?.steps.find((s) => s.name === name)}
					<li class="flex gap-2.5 rounded-lg border border-ink/10 p-2.5 text-xs">
						<span class="grid size-5 shrink-0 place-items-center rounded-full text-[10px] font-extrabold text-white {!r ? 'bg-ink/25' : r.ok ? 'bg-emerald-500' : 'bg-red-500'}" aria-hidden="true">{!r ? '–' : r.ok ? '✓' : '✕'}</span>
						<span class="min-w-0">
							<b class="block">{label}</b>
							{#if r && !r.ok}
								<span class="block text-[11px] font-semibold text-red-700">{name === 'listener' && r.code === 'stale' ? i18n.tx('qg.t.listener.stale', 'Terakhir terlihat {at}. Buka aplikasi Listener dan cek koneksi HP.').replace('{at}', fmt(r.message ?? null)) : fix}</span>
							{:else if r && name === 'listener'}
								<span class="muted block text-[11px]">{i18n.tx('qg.t.listener.ok', 'Terakhir terlihat {at}').replace('{at}', fmt(r.message ?? null))}</span>
							{:else if !r && qgForm?.qgTest}
								<span class="muted block text-[11px]">{i18n.tx('qg.t.skipped', 'Dilewati: langkah sebelumnya belum lengkap.')}</span>
							{/if}
						</span>
					</li>
				{/each}
			</ul>
			{#if qgForm?.qgTest}
				<p class="mt-3 rounded-xl px-3 py-2 text-xs font-extrabold {qgForm.qgTest.ok ? 'bg-emerald-500/15 text-emerald-700' : 'bg-red-500/15 text-red-700'}" role="status">
					{qgForm.qgTest.ok ? i18n.tx('qg.tester.ok', 'Semua syarat terpenuhi. QRISGate siap menerima transaksi.') : i18n.tx('qg.tester.fail', 'Belum siap. Perbaiki langkah yang bertanda ✕ lalu jalankan tes lagi.')}
				</p>
			{:else if qgForm?.qgTestError}
				<p class="mt-3 text-xs font-semibold text-red-700" role="alert">{i18n.tx('qg.tester.error', 'Tes tidak bisa dijalankan: QRISGate belum aktif di server ini.')}</p>
			{/if}
		</section>
	{/if}

	<!-- Aktivitas (tab) + top-up -->
	<div class="grid gap-4 lg:grid-cols-[minmax(0,1fr)_20rem]">
		<section class="card overflow-hidden">
			<div class="flex gap-1 border-b border-ink/10 px-2 font-mono text-xs font-bold" role="tablist">
				<button type="button" role="tab" aria-selected={qgAct === 'events'} class="tab" class:on={qgAct === 'events'} onclick={() => (qgAct = 'events')}>{t('qg.ev.title')} <span class="muted">{data.qgEvents.length}</span></button>
				<button type="button" role="tab" aria-selected={qgAct === 'topups'} class="tab" class:on={qgAct === 'topups'} onclick={() => (qgAct = 'topups')}>{t('qg.topup.list')} <span class="muted">{data.qgTopups.length}</span></button>
				<button type="button" role="tab" aria-selected={qgAct === 'history'} class="tab" class:on={qgAct === 'history'} onclick={() => (qgAct = 'history')}>{t('qg.hist.title')}</button>
			</div>
			<div class="max-h-[26rem] overflow-auto">
				{#if qgAct === 'events'}
					<p class="muted px-4 pt-3 text-[11px]">{t('qg.ev.help')}</p>
					{#if data.qgEvents.length === 0}
						<p class="muted p-4 font-mono text-xs">{t('qg.empty')}</p>
					{:else}
						<table>
							<thead><tr><th>{t('qg.col.date')}</th><th>{t('qg.ev.app')}</th><th>{t('qg.col.amount')}</th><th>{t('qg.col.status')}</th></tr></thead>
							<tbody>
								{#each data.qgEvents as ev (ev.id)}
									<tr class="align-top">
										<td class="whitespace-nowrap">{fmt(ev.received_at)}</td>
										<td><span class="font-mono">{ev.package}</span><br /><span class="muted">{ev.text}</span></td>
										<td class="whitespace-nowrap">{ev.amount ? formatIDR(ev.amount) : '—'}</td>
										<td class={ev.status === 'matched' ? 'text-emerald-700' : ev.status === 'unmatched' ? 'text-amber-700' : 'muted'}>{t(`qg.ev.${ev.status}` as const)}{ev.reason ? ' · ' + ev.reason : ''}</td>
									</tr>
								{/each}
							</tbody>
						</table>
					{/if}
				{:else if qgAct === 'topups'}
					{#if data.qgTopups.length === 0}
						<p class="muted p-4 font-mono text-xs">{t('qg.empty')}</p>
					{:else}
						<table>
							<thead><tr><th>{t('qg.col.date')}</th><th>{t('qg.col.amount')}</th><th>{t('qg.col.status')}</th><th></th></tr></thead>
							<tbody>
								{#each data.qgTopups as tp (tp.id)}
									<tr class="align-top">
										<td class="whitespace-nowrap">{fmt(tp.created_at)}</td>
										<td>{formatIDR(tp.amount)}</td>
										<td>
											{t(`qg.st.${tp.status}` as const)}{tp.method === 'qris' ? ' · QRIS' : ''}
											{#if data.qgQr[tp.id]}<div class="mt-2 w-40 rounded-lg bg-white p-2" aria-label="QRIS">{@html data.qgQr[tp.id]}</div>{/if}
										</td>
										<td>
											{#if tp.status === 'requested' && data.canEditQG}
												<form method="POST" action="?/qgCancel" use:enhance><input type="hidden" name="id" value={tp.id} /><button class="font-bold text-merah">{t('qg.cancel')}</button></form>
											{/if}
										</td>
									</tr>
								{/each}
							</tbody>
						</table>
					{/if}
				{:else if data.qgHistory.length === 0}
					<p class="muted p-4 font-mono text-xs">{t('qg.empty')}</p>
				{:else}
					<table>
						<thead><tr><th>{t('qg.col.date')}</th><th></th><th>{t('qg.col.amount')}</th></tr></thead>
						<tbody>
							{#each data.qgHistory as m, i (i)}
								<tr>
									<td class="whitespace-nowrap">{fmt(m.at)}</td>
									<td>{m.kind === 'qrisgate_topup' ? t('qg.hist.topup') : t('qg.hist.fee')}</td>
									<td class={m.direction === 'debit' ? 'text-red-700' : 'text-emerald-700'}>{m.direction === 'debit' ? '−' : '+'}{formatIDR(m.amount)}</td>
								</tr>
							{/each}
						</tbody>
					</table>
				{/if}
			</div>
		</section>

		<section class="card p-4">
			<h2 class="text-sm font-bold">{t('qg.topup.title')}</h2>
			<p class="mt-1 text-2xl font-extrabold {data.qgBalance < 0 ? 'text-red-700' : ''}">{formatIDR(data.qgBalance)}</p>
			{#if data.qgBalance < 0}<p class="muted mt-1 text-xs">{t('qg.bal.neg')}</p>{/if}
			{#if data.canEditQG}
				<form method="POST" action="?/qgTopupQris" use:enhance class="mt-3 grid gap-2">
					<input type="hidden" name="idem" value={data.qgIdem} />
					<label class="lbl" for="qg-amount">{t('qg.topup.amount')}</label>
					<input id="qg-amount" name="amount" inputmode="numeric" pattern="[0-9.]*" required class="inp" />
					<div class="grid grid-cols-2 gap-2">
						<button class="btn btn-red">{t('qg.topup.qris')}</button>
						<button formaction="?/qgTopup" class="btn btn-light">{t('qg.topup.submit')}</button>
					</div>
				</form>
				<p class="muted mt-2 text-[11px]"><b>QRIS:</b> {t('qg.topup.qrisHelp')}</p>
				<p class="muted mt-1 text-[11px]"><b>{i18n.tx('qg.topup.manual', 'Transfer')}:</b> {t('qg.topup.help')}</p>
				{#if qgForm?.topupError}<p class="mt-2 text-xs font-semibold text-red-700" role="alert">{qgForm.unavailable ? t('qg.qris.unavailable') : t('qg.err')}</p>{/if}
				{#if qgForm?.sentQris}<p class="mt-2 text-xs font-semibold text-emerald-700" role="status">{t('qg.sentQris')}</p>{/if}
				{#if qgForm?.sent}<p class="mt-2 text-xs font-semibold text-emerald-700" role="status">{t('qg.sent')}</p>{/if}
			{/if}
		</section>
	</div>
{/if}

<style>
	.hero { animation: hero-in 0.5s cubic-bezier(0.2, 0.8, 0.2, 1) both; }
	.cursor { color: #34d399; animation: blink 1s steps(2, start) infinite; }
	.tab { padding: 0.6rem 1rem; border-bottom: 2px solid transparent; margin-bottom: -1px; opacity: 0.6; }
	.tab:hover { opacity: 1; }
	.tab.on { opacity: 1; border-bottom-color: var(--color-merah); color: var(--color-merah); }
	@keyframes hero-in { from { opacity: 0; transform: translateY(-8px); } to { opacity: 1; transform: none; } }
	@keyframes blink { to { visibility: hidden; } }
	@media (prefers-reduced-motion: reduce) {
		.hero, .cursor { animation: none; }
	}
</style>
