<script lang="ts">
	import { enhance } from '$app/forms';
	import { onMount } from 'svelte';
	import { confirmDialog } from '../../../../../lib/ui/dialog.svelte';
	import GatewayLogo from '../../../../../lib/components/GatewayLogo.svelte';
	import type { UATStep } from './+page.server';

	// Hasil terakhir per nomor skenario; langkah berikutnya menimpa nomor yang sama.
	let results = $state<Record<string, UATStep>>({});
	let qr = $state<{ text: string; ref: string; img: string } | null>(null);
	let busy = $state<string | null>(null);
	let error = $state<string | null>(null);
	// Bukti dipotong rapi (tanpa scroll) sampai dibuka penuh, supaya bisa di-screenshot utuh.
	let full = $state<Record<string, boolean>>({});

	// Hasil dan QR terakhir disimpan di browser ini saja, supaya tidak hilang saat halaman dimuat ulang.
	const KEY = 'erapay.dana-uat';
	let loaded = $state(false);
	onMount(() => {
		try {
			const v = JSON.parse(localStorage.getItem(KEY) ?? 'null');
			if (v?.results) results = v.results;
			if (v?.qr?.text && v.qr.ref) showQR(v.qr.text, v.qr.ref);
		} catch {
			// penyimpanan diblokir atau rusak: mulai kosong
		}
		loaded = true;
	});
	$effect(() => {
		const v = JSON.stringify({ results, qr: qr && { text: qr.text, ref: qr.ref } });
		if (!loaded) return;
		try {
			localStorage.setItem(KEY, v);
		} catch {
			// penuh atau diblokir: hasil tetap tampil, hanya tidak tersimpan
		}
	});

	function showQR(text: string, ref: string) {
		qr = { text, ref, img: '' };
		import('qrcode').then((m) => m.default.toDataURL(text, { width: 240, margin: 1, errorCorrectionLevel: 'M' })).then((u) => qr && (qr.img = u));
	}

	function clearResults() {
		results = {};
		qr = null;
		full = {};
	}

	// Baris sheet 18.x dulu, lalu kasus negatif ASPI (TC-*), QR terakhir.
	const order = (no: string) => (no === 'QR' ? 99 : no.startsWith('TC-') ? 50 + Number(no.slice(3, 5)) / 100 : Number(no.split('.')[1] ?? 0));
	const rows = $derived(Object.values(results).sort((a, b) => order(a.no) - order(b.no)));
	const mandatory = $derived(rows.filter((s) => !s.optional && s.no !== 'QR'));
	const passed = $derived(mandatory.filter((s) => s.ok).length);

	function run(action: string) {
		return () => {
			busy = action;
			error = null;
			return async ({ result }: { result: { type: string; data?: Record<string, unknown> } }) => {
				busy = null;
				if (result.type === 'failure') return void (error = String(result.data?.error ?? 'Gagal.'));
				if (result.type !== 'success') return void (error = 'Sesi berakhir, muat ulang halaman.');
				for (const s of (result.data?.steps ?? []) as UATStep[]) {
					results[s.no] = s;
					if (s.qr && s.ref) showQR(s.qr, s.ref);
				}
			};
		};
	}

	const STEPS = [
		{ action: 'pending', label: 'Cek pending (18.15)', hint: 'Pindai QR di aplikasi DANA sandbox, JANGAN bayar, lalu klik.' },
		{ action: 'paid', label: 'Cek lunas (18.17)', hint: 'Bayar QR, lalu klik.' },
		{ action: 'refund', label: 'Refund (18.21, 18.22, TC-58-N)', hint: 'Setelah lunas. Refund berlebih (ditolak), lalu refund penuh Rp1.000.' }
	];

	// 1 positif + 1 negatif per API QR MPM ASPI (docs/integrations/dana-uat-qris-mpm-testcases.md).
	const API: { sc: string; name: string; pos: string; neg: string; note?: string; na?: boolean }[] = [
		{ sc: '47', name: 'Generate QR MPM', pos: '18.6', neg: '18.7' },
		{ sc: '48', name: 'Decode QR MPM', pos: 'TC-48-P', neg: 'TC-48-N', note: 'Sisi issuer: dibuktikan DANA tidak melayaninya untuk merchant', na: true },
		{ sc: '49', name: 'Payment Redirect (Apply OTT)', pos: 'TC-49-P', neg: 'TC-49-N', note: 'Sisi issuer: dibuktikan DANA tidak melayaninya untuk merchant', na: true },
		{ sc: '50', name: 'Payment Host to Host', pos: 'TC-50-P', neg: 'TC-50-N', note: 'Sisi issuer: dibuktikan DANA tidak melayaninya untuk merchant', na: true },
		{ sc: '51', name: 'Query Payment', pos: '18.15', neg: '18.16' },
		{ sc: '52', name: 'Payment Notification', pos: '18.17', neg: 'TC-56-N', note: 'Negatif diuji di verifikator callback EraPay' },
		{ sc: '77', name: 'Cancel Payment', pos: '18.19', neg: 'TC-57-N' },
		{ sc: '78', name: 'Refund Payment', pos: '18.21', neg: 'TC-58-N' }
	];
</script>

<svelte:head><title>UAT DANA QRIS MPM</title></svelte:head>

<div class="space-y-5">
	<header class="relative overflow-hidden rounded-2xl bg-linear-to-br from-merah-gelap via-merah-tua to-merah px-5 py-4 text-white shadow-md sm:px-6">
		<div class="pointer-events-none absolute -right-16 -top-20 size-56 rounded-full bg-emas/25 blur-3xl"></div>
		<p class="relative text-[10px] font-bold uppercase tracking-[.25em] text-white/60"><a href="/platform/gateways" class="hover:text-white">DEWA · Gateway</a> · Sandbox</p>
		<h1 class="relative mt-0.5 flex items-center gap-2 font-display text-2xl font-extrabold"><GatewayLogo code="dana" label="DANA" class="h-7 rounded bg-white px-1" /> Uji UAT QRIS MPM</h1>
		<p class="relative mt-1 text-xs leading-relaxed text-white/75">
			Menjalankan "Skenario Functional Test - QRIS MPM" ke sandbox DANA dengan kredensial sandbox tersimpan (jalur core). Baris abu-abu di sheet ditandai "tidak wajib". Tidak ada uang nyata.
		</p>
	</header>

	<section class="card space-y-4 p-4 sm:p-5">
		<div class="flex flex-wrap items-center gap-3">
			<span class="grid size-7 place-items-center rounded-full bg-merah text-xs font-extrabold text-white">1</span>
			<div class="min-w-0 flex-1">
				<h2 class="text-sm font-extrabold">Skenario otomatis</h2>
				<p class="muted text-[11px]">18.2–18.7, 18.16, 18.19, 18.20, TC-48 s.d. TC-50, TC-56-N, TC-57-N: signature rusak, field kosong, format salah, generate, merchant salah, API sisi issuer, notifikasi palsu, query, cancel.</p>
			</div>
			<form method="POST" action="?/run" use:enhance={run('auto')}>
				<input type="hidden" name="action" value="auto" />
				<button disabled={busy !== null} class="rounded-full bg-merah px-5 py-2 text-xs font-bold text-white shadow-sm transition hover:bg-merah-tua disabled:opacity-50">
					{busy === 'auto' ? 'Menjalankan…' : 'Jalankan'}
				</button>
			</form>
		</div>

		<div class="flex flex-wrap items-center gap-3 border-t border-ink/10 pt-4">
			<span class="grid size-7 place-items-center rounded-full bg-merah text-xs font-extrabold text-white">2</span>
			<div class="min-w-0 flex-1">
				<h2 class="text-sm font-extrabold">QR untuk diuji manual</h2>
				<p class="muted text-[11px]">Buat QR Rp1.000, lalu pindai atau bayar dengan aplikasi DANA sandbox.</p>
			</div>
			<form method="POST" action="?/run" use:enhance={run('qr')}>
				<input type="hidden" name="action" value="qr" />
				<button disabled={busy !== null} class="rounded-full border border-merah/40 bg-merah/10 px-5 py-2 text-xs font-bold text-merah transition hover:bg-merah/20 disabled:opacity-50">
					{busy === 'qr' ? 'Membuat…' : qr ? 'Buat QR baru' : 'Buat QR'}
				</button>
			</form>
		</div>

		{#if qr}
			<div class="grid gap-4 rounded-xl border border-ink/10 bg-ink/[.02] p-4 sm:grid-cols-[auto_1fr]">
				<div class="grid size-[240px] place-items-center rounded-lg bg-white">
					{#if qr.img}<img src={qr.img} alt="QRIS untuk diuji" width="240" height="240" />{:else}<span class="muted text-xs">Memuat QR…</span>{/if}
				</div>
				<div class="min-w-0 space-y-3">
					<p class="text-[11px]"><span class="font-bold uppercase tracking-wider text-ink/50">partnerReferenceNo</span><br /><code class="font-mono text-xs">{qr.ref}</code></p>
					<details>
						<summary class="cursor-pointer text-[11px] font-bold text-ink/60">Isi QR (teks)</summary>
						<textarea readonly rows="3" class="inp mt-1 font-mono text-[10px]" onfocus={(e) => e.currentTarget.select()}>{qr.text}</textarea>
					</details>
					<div class="space-y-2">
						{#each STEPS as s (s.action)}
							<form method="POST" action="?/run" use:enhance={run(s.action)} class="flex flex-wrap items-center gap-2">
								<input type="hidden" name="action" value={s.action} />
								<input type="hidden" name="ref" value={qr.ref} />
								<button disabled={busy !== null} class="rounded-full bg-ink px-4 py-1.5 text-xs font-bold text-surface transition hover:opacity-90 disabled:opacity-50">
									{busy === s.action ? 'Memproses…' : s.label}
								</button>
								<span class="muted text-[11px]">{s.hint}</span>
							</form>
						{/each}
					</div>
				</div>
			</div>
		{/if}

		{#if error}<p class="rounded-xl bg-red-500/10 px-3 py-2 text-xs font-semibold text-red-800" role="alert">{error}</p>{/if}
	</section>

	<section class="card overflow-hidden" aria-labelledby="uat-api">
		<div class="px-4 pt-4 sm:px-5">
			<h2 id="uat-api" class="text-sm font-extrabold">Test case per API ASPI</h2>
			<p class="muted text-[11px]">1 positif dan 1 negatif per API QR MPM (Aplikasi Pengujian ASPI), untuk Tim IT DANA. Terisi dari hasil di bawah.</p>
		</div>
		<div class="mt-3 overflow-x-auto">
			<table class="w-full text-left text-xs">
				<thead class="bg-gading text-[10px] uppercase tracking-wider text-ink/50">
					<tr><th class="px-4 py-2 sm:px-5">API</th><th class="px-3 py-2">Positif</th><th class="px-3 py-2">Negatif</th></tr>
				</thead>
				<tbody class="divide-y divide-ink/10">
					{#each API as a (a.sc)}
						<tr>
							<td class="px-4 py-2 sm:px-5"><b class="font-mono text-[11px] text-ink/50">{a.sc}</b> {a.name}{#if a.note}<span class="muted block text-[10px]">{a.note}</span>{/if}</td>
							{#each [a.pos, a.neg] as no, i (i)}
								<td class="whitespace-nowrap px-3 py-2">
									{#if results[no]}
										<a href="#uat-{no}" class="font-semibold hover:underline {results[no].ok ? 'text-emerald-700' : 'text-red-700'}">{results[no].ok ? (a.na ? '✓ N/A terbukti' : '✓ Lulus') : '✕ Tidak sesuai'}</a>
										<span class="muted font-mono text-[10px]">{no} · {results[no].got || '—'}</span>
									{:else}
										<span class="muted">Belum dijalankan <span class="font-mono text-[10px]">{no}</span></span>
									{/if}
								</td>
							{/each}
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
	</section>

	{#if rows.length}
		<section class="space-y-2" aria-labelledby="uat-res">
			<h2 id="uat-res" class="flex items-center gap-2 px-1 text-[11px] font-bold uppercase tracking-[.2em] text-ink/50">
				Hasil <span class="pill bg-ink/10 normal-case tracking-normal text-ink/70">wajib lulus {passed} / {mandatory.length}</span>
				<button type="button" onclick={async () => (await confirmDialog({ title: 'Kosongkan hasil?', message: 'Semua hasil dan QR yang tersimpan di browser ini dihapus.', confirmText: 'Ya, kosongkan' })) && clearResults()} class="ml-auto rounded-full border border-ink/15 px-3 py-1 normal-case tracking-normal text-ink/70 transition hover:bg-ink/5">Kosongkan hasil</button>
			</h2>
			<p class="muted px-1 text-[11px]">Tersimpan di browser ini saja (tidak ikut ke perangkat atau akun lain).</p>
			{#each rows as s (s.no)}
				<details id="uat-{s.no}" class="card scroll-mt-4 overflow-hidden {s.optional ? 'opacity-70' : ''}">
					<summary class="flex cursor-pointer list-none flex-wrap items-center gap-x-3 gap-y-1 px-4 py-3 transition hover:bg-ink/[.03] [&::-webkit-details-marker]:hidden">
						<span class="grid size-5 shrink-0 place-items-center rounded-full text-[10px] font-extrabold text-white {s.ok ? 'bg-emerald-500' : 'bg-red-500'}">{s.ok ? '✓' : '✕'}</span>
						<b class="w-12 font-mono text-xs">{s.no}</b>
						<span class="min-w-0 flex-1 text-xs font-semibold">{s.name}</span>
						{#if s.optional}<span class="pill bg-ink/10 text-ink/60">tidak wajib</span>{/if}
						<span class="font-mono text-[11px] text-ink/60">harap {s.expected} · dapat <b class={s.ok ? 'text-emerald-700' : 'text-red-700'}>{s.got || '—'}</b></span>
					</summary>
					<div class="space-y-2 border-t border-ink/10 bg-ink/[.02] p-4 text-[11px]">
						<p class="break-all"><b>URL</b> <code class="font-mono">{s.url}</code></p>
						<div class="grid gap-2 lg:grid-cols-2">
							{#each [{ label: 'Request', text: s.request }, { label: 'Response', text: s.response }] as b (b.label)}
								<div>
									<p class="mb-1 font-bold">{b.label}</p>
									<pre class="whitespace-pre-wrap break-all rounded-lg bg-surface p-2 font-mono text-[10px] {full[s.no] ? '' : 'max-h-80 overflow-hidden'}">{b.text}</pre>
								</div>
							{/each}
						</div>
						<button type="button" onclick={() => (full[s.no] = !full[s.no])} aria-expanded={!!full[s.no]} class="rounded-full border border-ink/15 px-3 py-1 text-[11px] font-bold text-ink/70 transition hover:bg-ink/5">
							{full[s.no] ? 'Ringkas' : 'Selengkapnya'}
						</button>
					</div>
				</details>
			{/each}
		</section>
	{/if}
</div>
