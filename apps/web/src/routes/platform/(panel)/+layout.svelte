<script lang="ts">
	import '../../../app.css';
	import { page } from '$app/state';
	import { afterNavigate } from '$app/navigation';
	import { createI18n, setI18n, getI18n } from '../../../lib/i18n/i18n.svelte';
	import Logo from '../../../lib/components/auth/Logo.svelte';
	import type { Key } from '../../../lib/i18n/messages';
	import { nav } from '../../dashboard/_components/nav';
	import LangSwitch from '../../../lib/components/LangSwitch.svelte';

	let { data, children } = $props();
	// svelte-ignore state_referenced_locally
	const i18n = createI18n(data.lang);
	setI18n(i18n);
	const { t } = getI18n();

	$effect(() => {
		document.documentElement.lang = i18n.lang;
	});

	// Menu finance/ops (/dashboard/finance/*) ikut tampil bila diizinkan hak akses; sesi DEWA yang sama dipakai di sana.
	const finance = $derived(
		nav.filter((n) => n.platform && data.menus.includes(n.href)).map((n) => ({ href: n.href.replace('/dashboard/', '/platform/'), label: n.label as string, icon: n.icon, raw: true }))
	);
	const base = [
		{ href: '/platform', label: 'pf.nav.overview', icon: 'M3 12 12 3l9 9M5 10v10h5v-6h4v6h5V10' },
		{ href: '/platform/tenants', label: 'pf.nav.tenants', icon: 'M3 21h18M5 21V7l7-4 7 4v14M9 9h1m4 0h1M9 13h1m4 0h1M9 17h1m4 0h1' },
		{ href: '/platform/transactions', label: 'pf.nav.trx', icon: 'M4 7h16M4 12h16M4 17h10' }
	];
	const rest = [
		{ href: '/platform/gateways', label: 'pf.nav.gateways', icon: 'M15 7a4 4 0 1 1-3.5 6L4 20.5V22h3v-2h2v-2h2l1.5-1.5' },
		{ href: '/platform/audit', label: 'pf.nav.audit', icon: 'M9 5h10M9 12h10M9 19h10M4 5h.01M4 12h.01M4 19h.01' },
		{ href: '/platform/access', label: 'pf.nav.access', icon: 'M12 3 4 6v6c0 5 3.5 8 8 9 4.5-1 8-4 8-9V6l-8-3Z' }
	];
	// Semua menu panel diatur RBAC (/v1/menus); bila daftar gagal dimuat, tampilkan semuanya agar tidak terkunci.
	const items = $derived(
		([...base, ...finance, ...rest] as { href: string; label: string; icon: string; raw?: boolean }[])
			.filter((n) => !data.menus.length || data.menus.includes(n.href.replace('/platform/finance', '/dashboard/finance')))
			.sort((a, b) => t(a.label as Key).localeCompare(t(b.label as Key), i18n.locale)) // urut abjad menurut label tampil
	);
	// Menu aktif = href terpanjang yang cocok; kalau tidak, "/platform" cocok untuk semua halaman di bawahnya.
	const current = $derived(
		items
			.filter((n) => page.url.pathname === n.href || page.url.pathname.startsWith(n.href + '/'))
			.sort((a, b) => b.href.length - a.href.length)[0]
	);
	const nama = $derived(data.user.email.split('@')[0]);
	const inisial = $derived(nama.slice(0, 2).toUpperCase());

	// HP: sidebar jadi laci dari kiri; tutup setelah pindah halaman.
	let open = $state(false);
	afterNavigate(() => (open = false));
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && (open = false)} />

<svelte:head>
	<link rel="preconnect" href="https://fonts.googleapis.com" />
	<link rel="preconnect" href="https://fonts.gstatic.com" crossorigin="anonymous" />
	<link
		href="https://fonts.googleapis.com/css2?family=Fraunces:opsz,wght@9..144,600;9..144,800&family=Plus+Jakarta+Sans:wght@400;500;600;700;800&display=swap"
		rel="stylesheet"
	/>
</svelte:head>

<div data-theme={data.theme} class="adm flex min-h-screen flex-col bg-page font-sans text-ink antialiased lg:flex-row">
	<!-- HP: bar atas dengan tombol buka laci menu -->
	<header class="sticky top-0 z-20 flex items-center gap-2 bg-merah-gelap px-3 py-2 text-white lg:hidden">
		<button type="button" onclick={() => (open = true)} aria-label={t('pf.menu')} aria-expanded={open} class="grid size-9 place-items-center rounded-md hover:bg-white/10">
			<svg viewBox="0 0 24 24" class="size-5" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M4 6h16M4 12h16M4 18h16" /></svg>
		</button>
		<span class="grid shrink-0 place-items-center rounded-md bg-white/95 px-1.5 py-0.5"><Logo class="h-6" /></span>
		<span class="truncate text-xs font-extrabold tracking-wide">{t('pf.brand')}</span>
	</header>

	{#if open}
		<button type="button" aria-label={t('pf.menu')} onclick={() => (open = false)} class="fixed inset-0 z-30 bg-black/50 lg:hidden"></button>
	{/if}

	<!-- Sidebar: sticky di layar lebar, laci dari kiri di HP -->
	<aside
		class="fixed inset-y-0 left-0 z-40 flex w-64 shrink-0 flex-col bg-merah-gelap text-white transition-[transform,visibility] duration-200 lg:visible lg:sticky lg:top-0 lg:z-20 lg:h-screen lg:w-52 lg:translate-x-0 {open ? 'translate-x-0' : 'invisible -translate-x-full'}"
	>
		<div class="flex items-center gap-2 border-b border-dashed border-white/15 px-3 py-3">
			<span class="grid shrink-0 place-items-center rounded-md bg-white/95 px-1.5 py-0.5"><Logo class="h-6" /></span>
			<div class="min-w-0 leading-tight">
				<div class="truncate text-xs font-extrabold tracking-wide">{t('pf.brand')}</div>
				<div class="-mt-0.5 text-[9px] tracking-[.2em] text-white/60 uppercase">DEWA · Platform Admin</div>
			</div>
		</div>

		<nav class="flex flex-1 flex-col gap-0.5 overflow-y-auto px-2 pt-2" aria-label={t('pf.menu')}>
			{#each items as n (n.href)}
				<a
					href={n.href}
					aria-current={current?.href === n.href ? 'page' : undefined}
					class="flex shrink-0 items-center gap-2 rounded-md px-2.5 py-1.5 text-xs font-bold whitespace-nowrap text-white/70 transition hover:bg-white/10 hover:text-white aria-[current=page]:bg-merah aria-[current=page]:text-white aria-[current=page]:shadow-sm"
				>
					<svg viewBox="0 0 24 24" class="size-4 shrink-0" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">{#if n.raw}{@html n.icon}{:else}<path d={n.icon} />{/if}</svg>
					{t(n.label as Key)}
				</a>
			{/each}
		</nav>

		<div class="border-t border-dashed border-white/15 p-2.5">
			<div class="flex items-center gap-3">
				<span class="grid size-7 shrink-0 place-items-center rounded bg-merah text-[11px] font-bold text-white">{inisial}</span>
				<span class="min-w-0 leading-tight">
					<span class="block truncate text-xs font-bold">{nama}</span>
					<span class="block truncate text-[10px] text-white/55">DEWA · {data.user.email}</span>
				</span>
			</div>
			<div class="mt-3 flex items-center gap-2">
				<LangSwitch btnClass="size-9 rounded-full border border-white/20 text-white/80 hover:bg-white/10" badgeClass="bg-emas text-merah-gelap" />
				<form method="POST" action="/platform/logout" class="flex-1">
					<button type="submit" class="w-full rounded-full border border-white/20 px-3 py-2 text-xs font-bold text-white/80 transition hover:bg-red-500/30 hover:text-white">
						{t('hdr.logout')}
					</button>
				</form>
			</div>
		</div>
	</aside>

	<div class="flex min-w-0 flex-1 flex-col">
		<main class="mx-auto w-full max-w-6xl flex-1 p-3 text-[13px] lg:p-4">
			{@render children()}
		</main>
		<footer class="muted border-t border-ink/10 px-5 py-3 text-center text-[10px]">{t('footer.tagline')}</footer>
	</div>
</div>
