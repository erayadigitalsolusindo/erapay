<script lang="ts">
	import { getI18n } from '../../../lib/i18n/i18n.svelte';
	import LangSwitch from '../../../lib/components/LangSwitch.svelte';

	type Theme = 'light' | 'dark' | 'system';
	let {
		user,
		theme = $bindable()
	}: { user: { email: string; fullName?: string; merchantId: string; permissions?: string[]; impersonating?: boolean }; theme: Theme } = $props();

	const i18n = getI18n();
	const { t } = i18n;
	const nama = $derived(user.fullName || user.email.split('@')[0]);
	const inisial = $derived(nama.slice(0, 2).toUpperCase());

	let menu = $state<'' | 'profil'>('');
	let profilMenu = $state<HTMLDivElement | null>(null);
	const toggle = (m: 'profil') => (e: Event) => {
		e.stopPropagation();
		menu = menu === m ? '' : m;
	};

	// Preferensi disimpan di cookie supaya server bisa merender tema/bahasa yang benar tanpa kedip.
	const simpan = (k: string, v: string) => {
		document.cookie = `${k}=${v}; path=/; max-age=31536000; samesite=lax`;
	};
	// Di SSR (tanpa matchMedia) mode system dianggap terang; sisi klien menyesuaikan saat hydrate.
	const gelapSekarang = () =>
		theme === 'dark' || (theme === 'system' && typeof matchMedia === 'function' && matchMedia('(prefers-color-scheme: dark)').matches);
	function gantiTema() {
		theme = gelapSekarang() ? 'light' : 'dark';
		simpan('erapay_theme', theme);
	}
	function layarPenuh() {
		if (document.fullscreenElement) document.exitFullscreen();
		else document.documentElement.requestFullscreen?.();
	}
	const tombolBulat =
		'grid size-7 place-items-center rounded-md bg-ink/5 hover:bg-ink/10 focus-visible:ring-4 focus-visible:ring-emas/60';
</script>

<!-- Tutup hanya saat klik di luar: klik di dalam menu (mis. tombol Keluar) harus tetap jalan. -->
<svelte:window
	onclick={(e) => {
		const t = e.target as Node | null;
		if (t && profilMenu?.contains(t)) return;
		menu = '';
	}}
	onkeydown={(e) => e.key === 'Escape' && (menu = '')}
/>

<header class="relative bg-surface">
	<div class="flex items-center justify-between gap-3 px-3 py-1.5 lg:px-4">
		<div></div>

		<div class="flex items-center gap-2">
			<button
				type="button"
				onclick={gantiTema}
				title={gelapSekarang() ? t('hdr.theme.light') : t('hdr.theme.dark')}
				aria-label={gelapSekarang() ? t('hdr.theme.light') : t('hdr.theme.dark')}
				class="grid size-8 place-items-center rounded-md bg-emas/20 text-amber-600 hover:bg-emas/30 focus-visible:ring-4 focus-visible:ring-emas/60"
			>
				{#if gelapSekarang()}
					<svg class="size-4" fill="none" stroke="currentColor" stroke-width="2" viewBox="0 0 24 24" aria-hidden="true"><path d="M21 12.8A9 9 0 1 1 11.2 3 7 7 0 0 0 21 12.8z"/></svg>
				{:else}
					<svg class="size-4" fill="none" stroke="currentColor" stroke-width="2" viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="4"/><path d="M12 2v2m0 16v2M4.9 4.9l1.4 1.4m11.4 11.4 1.4 1.4M2 12h2m16 0h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/></svg>
				{/if}
			</button>

			<div class="hidden items-center gap-1 rounded-md border border-ink/20 bg-surface p-0.5 sm:flex">
				<LangSwitch btnClass={tombolBulat} />
				<button type="button" onclick={layarPenuh} title={t('hdr.fullscreen')} aria-label={t('hdr.fullscreen')} class={tombolBulat}>
					<svg class="size-4" fill="none" stroke="currentColor" stroke-width="2" viewBox="0 0 24 24" aria-hidden="true"><path d="M4 9V4h5M20 9V4h-5M4 15v5h5M20 15v5h-5"/></svg>
				</button>
			</div>

			<div class="relative">
				<button type="button" onclick={toggle('profil')} aria-expanded={menu === 'profil'} class="flex items-center gap-2 rounded-md border border-ink/20 bg-surface py-0.5 pr-2 pl-0.5 hover:bg-ink/5 focus-visible:ring-2 focus-visible:ring-emas/60">
					<span class="grid size-7 place-items-center rounded bg-merah text-xs font-bold text-white">{inisial}</span>
					<span class="hidden min-w-0 text-left leading-tight md:block">
						<span class="block max-w-44 truncate text-xs font-semibold">{nama}</span>
						<span class="muted block max-w-44 truncate text-[10px]">{user.merchantId ? t('hdr.merchant', { id: user.merchantId }) : t('hdr.platform')}</span>
					</span>
					<svg class="size-4" fill="none" stroke="currentColor" stroke-width="2" viewBox="0 0 24 24" aria-hidden="true"><path d="m6 9 6 6 6-6"/></svg>
				</button>
				{#if menu === 'profil'}
					<div bind:this={profilMenu} class="card pop-menu absolute top-full right-0 z-30 mt-2 w-64 p-1.5 shadow-lg">
						<div class="flex items-center gap-3 px-3 py-2.5">
							<span class="grid size-9 shrink-0 place-items-center rounded-md bg-merah text-xs font-bold text-white">{inisial}</span>
							<span class="min-w-0">
								<span class="block truncate text-xs font-bold">{nama}</span>
								<span class="muted block truncate text-[11px]">{user.email}</span>
							</span>
						</div>
						<div class="my-1 h-px bg-ink/10"></div>
						{#if !user.impersonating}
							<a href="/dashboard/profil" onclick={() => (menu = '')} class="group flex items-center gap-2.5 rounded-lg px-3 py-2 text-xs font-semibold hover:bg-ink/5">
								<svg class="size-4 text-merah transition group-hover:scale-110" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="8" r="4"/><path d="M4 21a8 8 0 0 1 16 0"/></svg>
								{t('pr.menu')}
							</a>
						{/if}
						{#if user.merchantId && user.permissions?.includes('merchant:read')}
							<a href="/dashboard/merchant" onclick={() => (menu = '')} class="group flex items-center gap-2.5 rounded-lg px-3 py-2 text-xs font-semibold hover:bg-ink/5">
								<svg class="size-4 text-merah transition group-hover:scale-110" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" viewBox="0 0 24 24" aria-hidden="true"><path d="M4 9l1.5-5h13L20 9"/><path d="M4 9v11h16V9"/></svg>
								{t('nav.myMerchant')}
							</a>
						{/if}
						{#if user.merchantId && user.permissions?.includes('merchant:write')}
							<a href="/dashboard/onboarding" onclick={() => (menu = '')} class="group flex items-center gap-2.5 rounded-lg px-3 py-2 text-xs font-semibold hover:bg-ink/5">
								<svg class="size-4 text-merah transition group-hover:scale-110" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="8" r="4"/><path d="M4 21c0-4 4-6 8-6"/><path d="m16 19 2 2 4-4"/></svg>
								{t('nav.account')}
							</a>
						{/if}
						<form method="POST" action="/logout">
							<button type="submit" class="w-full rounded-lg px-3 py-2 text-left text-xs font-semibold text-red-700 hover:bg-red-500/10">{t('hdr.logout')}</button>
						</form>
					</div>
				{/if}
			</div>
		</div>
	</div>
	<div class="garis-emas h-px"></div>
</header>

<style>
	.pop-menu { transform-origin: top right; animation: pop-menu 0.18s cubic-bezier(0.2, 0.9, 0.3, 1.2) both; }
	@keyframes pop-menu { from { opacity: 0; transform: translateY(-6px) scale(0.96); } to { opacity: 1; transform: none; } }
</style>
