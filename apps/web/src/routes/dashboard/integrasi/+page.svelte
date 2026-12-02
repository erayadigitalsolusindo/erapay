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
		qgTest?: { ok: boolean; steps: { name: string; ok: boolean }[] };
		topupError?: boolean;
		sent?: boolean;
		sentQris?: boolean;
	};
	const qgForm = $derived(form as QGForm | null);
	// Top-up QRIS yang masih menunggu bayar: segarkan tiap 5 detik agar saldo naik begitu pembayaran masuk.
	const waiting = $derived(data.qgTopups.some((x) => x.method === 'qris' && x.status === 'requested'));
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
	async function decodeImage(e: Event) {
		decodeFail = false;
		const file = (e.target as HTMLInputElement).files?.[0];
		if (!file) return;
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
			if (r?.data) qrisText = r.data;
			else decodeFail = true;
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

	const curl = `curl -X POST ${API_HOST}/v1/payments \\
  -H "Authorization: Bearer epk_sbx_…" \\
  -H "Idempotency-Key: order-1001-v1" \\
  -H "Content-Type: application/json" \\
  -d '{"merchant_reference":"INV-1001","amount":25000,"currency":"IDR"}'`;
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
		<p class="mt-2 max-w-2xl text-[12px] leading-relaxed text-slate-400">{t('ig.intro')}</p>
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
	<p class="muted mb-4 max-w-2xl text-xs">{t('keys.note')}</p>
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
			<fieldset class="rounded-xl border border-ink/10 px-3 py-2">
				<legend class="px-1 text-xs font-bold">{t('keys.scopes')}</legend>
				{#each data.scopes as s (s.id)}
					<label class="flex items-center gap-2 py-1 text-xs"><input type="checkbox" class="accent-merah" name="scopes" value={s.id} checked={s.id !== 'report:read'} /> {i18n.tx(`scope.${s.id}`, s.label)} <code class="muted text-[11px]">{s.id}</code></label>
				{/each}
			</fieldset>
			<button type="submit" class="btn btn-red">{t('keys.createBtn')}</button>
		</form>

		<div class="overflow-hidden rounded-xl border border-white/10 bg-[#0b1020] font-mono text-[11px] text-slate-300 shadow-sm">
			<div class="flex items-center justify-between border-b border-white/10 px-4 py-2 text-slate-500"><span>quickstart.sh</span>
				<button type="button" class="rounded px-2 py-0.5 font-bold text-slate-300 hover:bg-white/10" onclick={() => copy('curl', curl)}>{copied === 'curl' ? t('keys.copied') : t('keys.copy')}</button></div>
			<pre class="overflow-x-auto p-4 leading-relaxed"><code>{curl}</code></pre>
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
									{#if keyState(k) === 'active'}
										<div class="flex flex-wrap items-center gap-2">
											<form method="POST" action="?/keyRotate" use:enhance class="flex items-center gap-2">
												<input type="hidden" name="id" value={k.id} />
												<div class="muted flex items-center gap-1 text-[11px]"><span>{t('keys.grace')}</span>
													<Combobox id={`grace-${k.id}`} name="grace" class="w-28" value="3600" options={[{ value: '0', label: '0' }, { value: '3600', label: t('keys.grace.1h') }, { value: '86400', label: t('keys.grace.24h') }]} />
												</div>
												<button type="submit" class="btn btn-light">{t('keys.rotate')}</button>
											</form>
											<form method="POST" action="?/keyRevoke" use:enhance={withConfirm({ variant: 'danger', title: 'Cabut key', successMessage: 'Key dicabut.', confirmText: 'Ya, cabut', message: t('keys.revokeConfirm', { name: k.name }) })}>
												<input type="hidden" name="id" value={k.id} />
												<button type="submit" class="btn btn-danger">{t('keys.revoke')}</button>
											</form>
										</div>
									{:else if keyState(k) === 'revoked'}
										<form method="POST" action="?/keyDelete" use:enhance={withConfirm({ variant: 'danger', title: 'Hapus permanen', successMessage: 'Key dihapus.', confirmText: 'Ya, hapus', message: `Hapus permanen key "${k.name}"? Tindakan ini tidak bisa dibatalkan.` })}>
											<input type="hidden" name="id" value={k.id} />
											<button type="submit" class="btn btn-danger">Hapus</button>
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

{#if tab === 'webhooks' && data.canHooks}
	<p class="muted mb-4 max-w-2xl text-xs">{t('wh.note')}</p>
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

{#if tab === 'qrisgate' && data.canQG}
	<p class="mb-5 rounded-xl border border-emas/60 bg-emas/10 px-4 py-3 text-xs font-semibold" role="note">💬 {t('qg.contact')}</p>
{/if}

{#if tab === 'qrisgate' && data.qgAccount}
	{#if qgForm?.newSecret}
		{@render secretBox('qgsecret', t('qg.sec.created'), t('qg.sec.warn'), qgForm.newSecret)}
		<p class="mb-5 -mt-3 text-xs">
			<button type="button" class="rounded-full border border-ink/20 px-3 py-1.5 font-bold hover:bg-ink/5" onclick={() => copy('qglink', setupLink(qgForm.newSecret!))}>
				{copied === 'qglink' ? t('keys.copied') : i18n.tx('qg.setupLink', 'Salin tautan setup untuk HP')}
			</button>
			<span class="muted ml-2">{i18n.tx('qg.setupLink.hint', 'Kirim ke HP, lalu di aplikasi Listener tekan "Tempel tautan setup dari EraPay". URL, rahasia, dan paket terisi otomatis.')}</span>
		</p>
	{/if}
	<section class="card mb-5 p-5" role="status">
		<p class="text-sm font-bold">{t(`qg.acc.${qgState}` as const)}</p>
		<p class="muted mt-1 text-xs">{t(`qg.acc.${qgState}.note` as const)}</p>
		<p class="mt-2 text-xs font-semibold">{data.qgFee > 0 ? t('qg.fee.some').replace('{amount}', formatIDR(data.qgFee)) : t('qg.fee.zero')}</p>
	</section>
	<p class="muted mb-4 text-xs">{t('qg.acc.help')}</p>

	<div class="mb-5 grid gap-5 md:grid-cols-2">
		<section class="card p-5">
			<h2 class="text-sm font-bold">{t('qg.how.title')}</h2>
			<ol class="mt-2 list-decimal space-y-1 pl-5 text-xs">
				<li>{t('qg.how.1')}</li>
				<li>{t('qg.how.2')}</li>
				<li>{t('qg.how.3')}</li>
			</ol>
		</section>
		<section class="card p-5">
			<h2 class="text-sm font-bold">{t('qg.diff.title')}</h2>
			<ul class="mt-2 list-disc space-y-1 pl-5 text-xs">
				<li>{t('qg.diff.1')}</li>
				<li>{t('qg.diff.2')}</li>
				<li>{t('qg.diff.3')}</li>
			</ul>
		</section>
	</div>

	<!-- 1. QRIS statis -->
	<section class="card mb-5 p-5">
		<h2 class="text-sm font-bold">1. {t('qg.s1.title')}</h2>
		<p class="muted mt-1 mb-3 text-xs">{t('qg.s1.help')}</p>
		{#if qa?.has_qris}<p class="mb-2 text-xs font-semibold text-emerald-700">✓ {t('qg.s1.saved')}: <b>{qa.qris_name}</b></p>
			{#if qrisImg}<img src={qrisImg} alt={i18n.tx('qg.s1.current', 'QRIS statis yang dipakai QRISGate')} width="240" height="240" class="mb-1 rounded-lg border border-ink/10 bg-white" />
				<p class="muted mb-3 text-xs">{i18n.tx('qg.s1.current', 'QRIS statis yang dipakai QRISGate')}. {i18n.tx('qg.s1.refresh', 'Habis ganti di ARUS Mobile? Muat ulang halaman ini.')}</p>{/if}{/if}
		{#if data.canEditQG}
			<form method="POST" action="?/qgQris" use:enhance autocomplete="off" class="grid w-full gap-3">
				<div>
					<label class="lbl mb-1" for="ig-qg-img">{t('qg.s1.image')}</label>
					<input id="ig-qg-img" type="file" accept="image/*" onchange={decodeImage} class="inp" />
					{#if decodeFail}<p class="mt-1 text-xs font-semibold text-red-700" role="alert">{t('qg.s1.decodeFail')}</p>{/if}
				</div>
				<div>
					<label class="lbl mb-1" for="ig-qg-qris">{t('qg.s1.text')}</label>
					<textarea id="ig-qg-qris" name="payload" bind:value={qrisText} required rows="4" maxlength="1024" placeholder="000201010211…" class="inp w-full font-mono text-[11px]"></textarea>
				</div>
				<div><button class="rounded-full bg-merah px-5 py-2 text-xs font-bold text-white">{t('qg.s1.save')}</button></div>
			</form>
			{#if qgForm?.accountError === 'qris'}<p class="mt-2 text-xs font-semibold text-red-700" role="alert">{qgForm.unavailable ? t('qg.acc.unavailable') : t('qg.s1.invalid')}</p>{/if}
			{#if qgForm?.savedQris}<p class="mt-2 text-xs font-semibold text-emerald-700" role="status">{t('qg.acc.saved')}</p>{/if}
		{/if}
	</section>

	<!-- 2. Paket aplikasi -->
	<section class="card mb-5 p-5">
		<h2 class="text-sm font-bold">2. {t('qg.s2.title')}</h2>
		<p class="muted mt-1 mb-3 text-xs">{t('qg.s2.help')}</p>
		{#if data.canEditQG}
			<form method="POST" action="?/qgPackages" use:enhance autocomplete="off" class="grid w-full gap-3">
				<textarea name="packages" bind:value={pkgText} required rows="3" placeholder={'com.gojek.app\nid.dana'} class="inp w-full font-mono text-[11px]"></textarea>
				<div><button class="rounded-full bg-merah px-5 py-2 text-xs font-bold text-white">{t('qg.s2.save')}</button></div>
			</form>
			{#if qgForm?.accountError === 'packages'}<p class="mt-2 text-xs font-semibold text-red-700" role="alert">{qgForm.unavailable ? t('qg.acc.unavailable') : t('qg.s2.invalid')}</p>{/if}
			{#if qgForm?.savedPackages}<p class="mt-2 text-xs font-semibold text-emerald-700" role="status">{t('qg.acc.saved')}</p>{/if}
		{/if}
	</section>

	<!-- Nominal persis: hanya status; DEWA yang mengaturnya atas permintaan tenant -->
	<section class="card mb-5 p-5">
		<h2 class="text-sm font-bold">{t('qg.exact.title')}</h2>
		<p class="muted mt-1 mb-2 text-xs">{t('qg.exact.helpTenant')}</p>
		<p class="text-xs font-bold {data.qgAccount?.exact_amount ? 'text-emerald-700' : 'text-slate-600'}">{data.qgAccount?.exact_amount ? t('qg.exact.on') : t('qg.exact.off')}</p>
	</section>

	<!-- 3. Listener -->
	<section class="card mb-5 p-5">
		<h2 class="text-sm font-bold">3. {t('qg.s3.title')}</h2>
		<p class="muted mt-1 mb-3 text-xs">{t('qg.s3.help')}</p>
		<p class="mb-1 text-xs font-semibold">{t('qg.acc.hook')}</p>
		<div class="mb-3 flex flex-wrap items-center gap-2">
			<code class="block min-w-0 flex-1 rounded bg-ink/5 p-2 text-[11px] break-all">{qgHook}</code>
			<button type="button" class="rounded-md border border-ink/15 px-3 py-1.5 text-[11px] font-bold hover:bg-ink/5" onclick={() => copy('qghook', qgHook)}>{copied === 'qghook' ? t('keys.copied') : t('keys.copy')}</button>
		</div>
		{#if qa?.has_secret}<p class="mb-2 text-xs font-semibold">{t('qg.s3.secret')}: <span class="font-mono">{qa.secret_hint}</span></p>{/if}
		{#if data.canEditQG}
			<form method="POST" action="?/qgSecret" use:enhance>
				<button class="rounded-full bg-merah px-5 py-2 text-xs font-bold text-white">{qa?.has_secret ? t('qg.s3.rotate') : t('qg.s3.create')}</button>
				<p class="muted mt-1 text-[11px]">{t('qg.s3.note')}</p>
			</form>
			{#if qgForm?.accountError === 'secret'}<p class="mt-2 text-xs font-semibold text-red-700" role="alert">{qgForm.unavailable ? t('qg.acc.unavailable') : t('qg.s2.invalid')}</p>{/if}
			{#if qa?.has_secret}
				<form method="POST" action="?/qgTest" use:enhance class="mt-4 border-t border-ink/10 pt-4">
					<button class="rounded-full border border-ink/20 px-5 py-2 text-xs font-bold hover:bg-ink/5">{t('qg.test.btn')}</button>
					<p class="muted mt-1 text-[11px]">{t('qg.test.note')}</p>
				</form>
				{#if qgForm?.qgTest}
					<div class="mt-2 text-xs" role="status">
						<p class="font-bold {qgForm.qgTest.ok ? 'text-emerald-700' : 'text-red-700'}">{qgForm.qgTest.ok ? t('qg.test.ok') : t('qg.test.fail')}</p>
						<ul class="mt-1 space-y-0.5">
							{#each qgForm.qgTest.steps as st (st.name)}<li class={st.ok ? 'text-emerald-700' : 'text-red-700'}>{st.ok ? '✓' : '✗'} {st.name === 'signature' ? t('qg.test.signature') : t('qg.test.secret')}</li>{/each}
						</ul>
					</div>
				{/if}
			{/if}
		{/if}
	</section>

	<!-- Aplikasi Listener (APK) -->
	{#if data.qgListener}
		<section class="card mb-5 p-5">
			<h2 class="text-sm font-bold">{t('qg.apk.title')}</h2>
			<p class="muted mt-1 mb-3 max-w-2xl text-xs">{t('qg.apk.help')}</p>
			{#if data.qgListener.available && data.qgListener.release}
				<p class="text-xs font-semibold">v{data.qgListener.release.version_name} · {(data.qgListener.release.size_bytes / 1048576).toFixed(1)} MB · {fmt(data.qgListener.release.created_at)}</p>
				{#if data.qgListener.release.note}<p class="muted mt-1 text-xs">{data.qgListener.release.note}</p>{/if}
				<p class="mt-1 break-all font-mono text-[10px] opacity-60">sha256 {data.qgListener.release.sha256}</p>
				<a href="/dashboard/qrisgate/apk" download class="mt-3 inline-block rounded-full bg-merah px-5 py-2 text-xs font-bold text-white">{t('qg.apk.download')}</a>
				<ol class="muted mt-3 list-decimal space-y-1 pl-5 text-xs">
					<li>{t('qg.apk.s1')}</li>
					<li>{t('qg.apk.s2')}</li>
					<li>{t('qg.apk.s3')}</li>
					<li>{t('qg.apk.s4')}</li>
				</ol>
			{:else}
				<p class="muted text-xs">{t('qg.apk.none')}</p>
			{/if}
		</section>
	{/if}

	<!-- Notifikasi yang diterima -->
	<section class="card mb-5 overflow-x-auto p-5">
		<h2 class="mb-1 text-sm font-bold">{t('qg.ev.title')}</h2>
		<p class="muted mb-3 text-xs">{t('qg.ev.help')}</p>
		{#if data.qgEvents.length === 0}
			<p class="muted text-xs">{t('qg.empty')}</p>
		{:else}
			<table class="w-full text-left text-xs">
				<thead><tr><th class="py-1">{t('qg.col.date')}</th><th>{t('qg.ev.app')}</th><th>{t('qg.col.amount')}</th><th>{t('qg.col.status')}</th></tr></thead>
				<tbody>
					{#each data.qgEvents as ev (ev.id)}
						<tr class="border-t border-ink/10 align-top">
							<td class="py-1.5">{fmt(ev.received_at)}</td>
							<td><span class="font-mono">{ev.package}</span><br /><span class="muted">{ev.text}</span></td>
							<td>{ev.amount ? 'Rp' + ev.amount.toLocaleString('id-ID') : '—'}</td>
							<td class={ev.status === 'matched' ? 'text-emerald-700' : ev.status === 'unmatched' ? 'text-amber-700' : 'muted'}>{t(`qg.ev.${ev.status}` as const)}{ev.reason ? ' · ' + ev.reason : ''}</td>
						</tr>
					{/each}
				</tbody>
			</table>
		{/if}
	</section>

	<!-- Saldo & top-up biaya QRISGate -->
	<section class="card mb-5 p-5">
		<p class="muted text-xs font-semibold">{t('qg.bal.title')}</p>
		<p class="mt-1 text-2xl font-extrabold {data.qgBalance < 0 ? 'text-red-700' : ''}">{formatIDR(data.qgBalance)}</p>
		{#if data.qgBalance < 0}<p class="muted mt-1 text-xs">{t('qg.bal.neg')}</p>{/if}
	</section>

	<section class="card mb-5 p-5">
		<h2 class="text-sm font-bold">{t('qg.topup.title')}</h2>
		<p class="muted mt-1 mb-3 max-w-2xl text-xs">{t('qg.topup.help')}</p>
		{#if data.canEditQG}
			<form method="POST" action="?/qgTopup" use:enhance class="flex flex-wrap items-end gap-3">
				<input type="hidden" name="idem" value={data.qgIdem} />
				<div>
					<label class="lbl mb-1" for="qg-amount">{t('qg.topup.amount')}</label>
					<input id="qg-amount" name="amount" inputmode="numeric" pattern="[0-9.]*" required class="inp" />
				</div>
				<button class="rounded-full bg-merah px-5 py-2 text-xs font-bold text-white">{t('qg.topup.submit')}</button>
			</form>
			<form method="POST" action="?/qgTopupQris" use:enhance class="mt-3 flex flex-wrap items-end gap-3">
				<input type="hidden" name="idem" value={data.qgIdem + '-q'} />
				<div>
					<label class="lbl mb-1" for="qg-amount-qris">{t('qg.topup.amount')}</label>
					<input id="qg-amount-qris" name="amount" inputmode="numeric" pattern="[0-9.]*" required class="inp" />
				</div>
				<button class="rounded-full bg-emas px-5 py-2 text-xs font-bold text-ink">{t('qg.topup.qris')}</button>
			</form>
			<p class="muted mt-1 text-[11px]">{t('qg.topup.qrisHelp')}</p>
			{#if qgForm?.topupError}<p class="mt-2 text-xs font-semibold text-red-700" role="alert">{qgForm.unavailable ? t('qg.qris.unavailable') : t('qg.err')}</p>{/if}
			{#if qgForm?.sentQris}<p class="mt-2 text-xs font-semibold text-emerald-700" role="status">{t('qg.sentQris')}</p>{/if}
			{#if qgForm?.sent}<p class="mt-2 text-xs font-semibold text-emerald-700" role="status">{t('qg.sent')}</p>{/if}
		{/if}
	</section>

	<section class="card mb-5 overflow-x-auto p-5">
		<h2 class="mb-2 text-sm font-bold">{t('qg.topup.list')}</h2>
		{#if data.qgTopups.length === 0}
			<p class="muted text-xs">{t('qg.empty')}</p>
		{:else}
			<table class="w-full text-left text-xs">
				<thead><tr><th class="py-1">{t('qg.col.date')}</th><th>{t('qg.col.amount')}</th><th>{t('qg.col.status')}</th><th></th></tr></thead>
				<tbody>
					{#each data.qgTopups as tp (tp.id)}
						<tr class="border-t border-ink/10">
							<td class="py-1.5">{fmt(tp.created_at)}</td>
							<td>{formatIDR(tp.amount)}</td>
							<td>
								{t(`qg.st.${tp.status}` as const)}{tp.method === 'qris' ? ' · QRIS' : ''}
								{#if data.qgQr[tp.id]}
									<div class="mt-2 w-40 rounded-lg bg-white p-2" aria-label="QRIS">{@html data.qgQr[tp.id]}</div>
								{/if}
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
	</section>

	<section class="card mb-5 overflow-x-auto p-5">
		<h2 class="mb-2 text-sm font-bold">{t('qg.hist.title')}</h2>
		{#if data.qgHistory.length === 0}
			<p class="muted text-xs">{t('qg.empty')}</p>
		{:else}
			<table class="w-full text-left text-xs">
				<thead><tr><th class="py-1">{t('qg.col.date')}</th><th></th><th>{t('qg.col.amount')}</th></tr></thead>
				<tbody>
					{#each data.qgHistory as m, i (i)}
						<tr class="border-t border-ink/10">
							<td class="py-1.5">{fmt(m.at)}</td>
							<td>{m.kind === 'qrisgate_topup' ? t('qg.hist.topup') : t('qg.hist.fee')}</td>
							<td class={m.direction === 'debit' ? 'text-red-700' : 'text-emerald-700'}>{m.direction === 'debit' ? '−' : '+'}{formatIDR(m.amount)}</td>
						</tr>
					{/each}
				</tbody>
			</table>
		{/if}
	</section>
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
