<!--
  Pemilih satu tanggal bergaya dasbor (pasangan DateRange): tombol ringkas + popover kalender
  dengan lompatan bulan/tahun. Nilai dikirim sebagai <input type="hidden"> (YYYY-MM-DD).
-->
<script lang="ts">
	import { getI18n } from '../i18n/i18n.svelte';

	let {
		value = $bindable(''),
		name,
		id = 'dp',
		min = '',
		max = '',
		align = 'left'
	}: { value?: string; name?: string; id?: string; min?: string; max?: string; align?: 'left' | 'right' } = $props();

	const i18n = getI18n();
	const { t } = i18n;

	const iso = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
	const today = new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Jakarta' }).format(new Date());
	const parse = (s: string) => {
		const [y, m, d] = s.split('-').map(Number);
		return new Date(y, m - 1, d);
	};
	// Rentang [a, b] berada di luar batas min/max sepenuhnya.
	const outside = (a: string, b: string) => (!!max && a > max) || (!!min && b < min);

	let open = $state(false);
	let mode = $state<'day' | 'month' | 'year'>('day');
	let view = $state(new Date());
	let root: HTMLDivElement;

	const label = (s: string) => parse(s).toLocaleDateString(i18n.locale, { day: 'numeric', month: 'long', year: 'numeric' });

	function show() {
		view = parse(value || (max && max < today ? max : today));
		view.setDate(1);
		mode = value ? 'day' : 'year';
		open = true;
	}
	function pick(s: string) {
		value = s;
		open = false;
	}

	const year = $derived(view.getFullYear());
	const yearStart = $derived(year - (year % 12));
	const title = $derived(
		mode === 'day' ? view.toLocaleDateString(i18n.locale, { month: 'long', year: 'numeric' }) : mode === 'month' ? String(year) : `${yearStart} – ${yearStart + 11}`
	);
	const shift = (n: number) =>
		(view = new Date(year + (mode === 'year' ? 12 * n : mode === 'month' ? n : 0), view.getMonth() + (mode === 'day' ? n : 0), 1));

	const weekdays = $derived(Array.from({ length: 7 }, (_, i) => new Date(2024, 0, 1 + i).toLocaleDateString(i18n.locale, { weekday: 'short' }))); // 1 Jan 2024 = Senin
	const months = $derived(Array.from({ length: 12 }, (_, i) => new Date(2024, i, 1).toLocaleDateString(i18n.locale, { month: 'short' })));
	const cells = $derived.by(() => {
		const m = view.getMonth();
		const lead = (new Date(year, m, 1).getDay() + 6) % 7; // minggu mulai Senin
		const n = new Date(year, m + 1, 0).getDate();
		return [...Array(lead).fill(null), ...Array.from({ length: n }, (_, i) => iso(new Date(year, m, i + 1)))] as (string | null)[];
	});

	$effect(() => {
		if (!open) return;
		const away = (e: PointerEvent) => {
			if (!root.contains(e.target as Node)) open = false;
		};
		const esc = (e: KeyboardEvent) => e.key === 'Escape' && (open = false);
		document.addEventListener('pointerdown', away);
		document.addEventListener('keydown', esc);
		return () => {
			document.removeEventListener('pointerdown', away);
			document.removeEventListener('keydown', esc);
		};
	});

	const cellCls = 'grid place-items-center rounded-md text-xs transition disabled:cursor-not-allowed disabled:opacity-30';
</script>

<div class="relative" bind:this={root}>
	<input type="hidden" {name} {value} />
	<button type="button" {id} class="inp flex items-center gap-2 text-left disabled:cursor-not-allowed" aria-haspopup="dialog" aria-expanded={open} onclick={() => (open ? (open = false) : show())}>
		<svg viewBox="0 0 24 24" class="size-4 shrink-0 text-ink/50" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="5" width="18" height="16" rx="2" /><path d="M16 3v4M8 3v4M3 10h18" /></svg>
		<span class="truncate {value ? '' : 'muted'}">{value ? label(value) : t('dp.placeholder')}</span>
	</button>

	{#if open}
		<div role="dialog" aria-label={t('dp.placeholder')} class="absolute {align === 'right' ? 'right-0' : 'left-0'} z-30 mt-1 w-64 rounded-lg border border-ink/15 bg-surface p-2 shadow-xl">
			<div class="mb-1 flex items-center justify-between">
				<button type="button" class="grid size-7 place-items-center rounded-md hover:bg-ink/5" aria-label={t('dr.prev')} onclick={() => shift(-1)}>
					<svg viewBox="0 0 24 24" class="size-4" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="m15 6-6 6 6 6" /></svg>
				</button>
				<button type="button" class="rounded-md px-2 py-1 text-xs font-bold capitalize hover:bg-ink/5" disabled={mode === 'year'} onclick={() => (mode = mode === 'day' ? 'month' : 'year')}>{title}</button>
				<button type="button" class="grid size-7 place-items-center rounded-md hover:bg-ink/5" aria-label={t('dr.next')} onclick={() => shift(1)}>
					<svg viewBox="0 0 24 24" class="size-4" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="m9 6 6 6-6 6" /></svg>
				</button>
			</div>

			{#if mode === 'day'}
				<div class="grid grid-cols-7 text-center text-[10px] font-bold text-ink/50">
					{#each weekdays as w (w)}<span class="py-1">{w}</span>{/each}
				</div>
				<div class="grid grid-cols-7 gap-y-0.5">
					{#each cells as c, i (i)}
						{#if c}
							<button
								type="button"
								class="{cellCls} mx-auto size-8 {c === value ? 'bg-merah font-bold text-white' : 'hover:bg-ink/5'} {c === today && c !== value ? 'ring-1 ring-merah/50' : ''}"
								aria-pressed={c === value}
								aria-label={label(c)}
								disabled={outside(c, c)}
								onclick={() => pick(c)}>{Number(c.slice(8))}</button
							>
						{:else}
							<span></span>
						{/if}
					{/each}
				</div>
			{:else if mode === 'month'}
				<div class="grid grid-cols-3 gap-1">
					{#each months as m, i (i)}
						{@const first = iso(new Date(year, i, 1))}
						<button
							type="button"
							class="{cellCls} h-9 capitalize {value.slice(0, 7) === first.slice(0, 7) ? 'bg-merah font-bold text-white' : 'hover:bg-ink/5'}"
							disabled={outside(first, iso(new Date(year, i + 1, 0)))}
							onclick={() => ((view = new Date(year, i, 1)), (mode = 'day'))}>{m}</button
						>
					{/each}
				</div>
			{:else}
				<div class="grid grid-cols-3 gap-1">
					{#each Array.from({ length: 12 }, (_, i) => yearStart + i) as y (y)}
						<button
							type="button"
							class="{cellCls} h-9 {value.startsWith(String(y)) ? 'bg-merah font-bold text-white' : 'hover:bg-ink/5'}"
							disabled={outside(`${y}-01-01`, `${y}-12-31`)}
							onclick={() => ((view = new Date(y, view.getMonth(), 1)), (mode = 'month'))}>{y}</button
						>
					{/each}
				</div>
			{/if}
		</div>
	{/if}
</div>
