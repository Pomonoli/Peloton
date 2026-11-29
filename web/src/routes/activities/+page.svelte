<script lang="ts">
	import {
		activeSport,
		loadSportFilters,
		saveSportFilters,
		sportHref,
		sportOf
	} from '#lib/sport.js';
	const running = activeSport() === 'run';
	import Icon from '#lib/components/Icon.svelte';
	import FilterSheet from '#lib/components/FilterSheet.svelte';
	import ActivityList from '#lib/components/ActivityList.svelte';
	import type { FeedActivity } from '#lib/activity-feed.js';
	import { memberURL } from '#lib/member.js';
	import { onDestroy, untrack } from 'svelte';
	import { signInURL } from '#lib/auth-navigation.js';
	import { refreshAll } from '$app/navigation';
	import { page } from '$app/state';
	import { m } from '#lib/paraglide/messages.js';
	import ActivityFilterBar from '#lib/components/ActivityFilterBar.svelte';
	import { ActivityFilter, type ActivityFacets } from '#lib/activity-filter.svelte.js';
	import type { Snapshot } from './$types';

	let { data } = $props();

	type Feed = {
		total: number;
		matched: number;
		facets: ActivityFacets;
		activities: FeedActivity[];
		has_more: boolean;
	};
	const PAGE_SIZE = 50;

	// The standard filter (shared with /heatmap), seeded from ?from=&to= etc.
	const filter = new ActivityFilter(page.url.searchParams, sportOf(page.url));

	function captureFilters() {
		return {
			type: filter.type,
			discipline: filter.discipline,
			sort: filter.sort,
			from: filter.from,
			to: filter.to,
			year: filter.year,
			preset: filter.preset,
			gearId: filter.gearId,
			rangesSI: $state.snapshot(filter.rangesSI),
			moreFilters: filter.moreFilters
		};
	}

	// URL filters supplied by a deep link take precedence over the last view.
	const filterStorageKey = untrack(
		() => `activities.${data.user?.id ?? ''}.${data.member?.id ?? ''}`
	);
	if (
		!filter.rangesActive &&
		!['type', 'discipline', 'from', 'to', 'gear_id', 'sort'].some((key) =>
			page.url.searchParams.has(key)
		)
	) {
		const saved = loadSportFilters<ReturnType<typeof captureFilters>>(filterStorageKey);
		if (saved) restoreFilters(saved);
	}
	$effect(() => saveSportFilters(filterStorageKey, captureFilters()));

	function restoreFilters(
		saved: ReturnType<typeof captureFilters> & {
			ranges?: Partial<Record<'duration' | 'hr' | 'power', { min: string; max: string }>>;
		}
	) {
		const values = captureFilters();
		for (const key of Object.keys(values) as (keyof typeof values)[]) {
			if (key in saved) Object.assign(filter, { [key]: saved[key] });
		}
		if (!saved.rangesSI && saved.ranges) {
			for (const spec of filter.rangeSpecs) {
				if (spec.key !== 'duration' && spec.key !== 'hr' && spec.key !== 'power') continue;
				const range = saved.ranges[spec.key];
				if (!range) continue;
				for (const bound of ['min', 'max'] as const) {
					const value = String(range[bound] ?? '').trim();
					filter.setRangeValue(spec, bound, value ? Number(value) : undefined);
				}
			}
		}
	}

	export const snapshot: Snapshot<ReturnType<typeof captureFilters>> = {
		capture: captureFilters,
		restore: restoreFilters
	};

	// Debounce free-text numeric/date input so we don't re-query per keystroke.
	// The effect also runs once on mount — skip that, or the initial load
	// double-fetches (once immediately, once when the timer fires).
	let debounced = $state(0);
	let debounceTimer: ReturnType<typeof setTimeout> | undefined;
	let debounceInit = false;
	$effect(() => {
		void filter.textKey;
		if (!debounceInit) {
			debounceInit = true;
			return;
		}
		clearTimeout(debounceTimer);
		debounceTimer = setTimeout(() => (debounced += 1), 350);
	});

	let feed = $state<Feed | null>(null);
	let items = $state<FeedActivity[]>([]);
	let pageNum = $state(1);
	let loading = $state(true);
	let failure = $state<'request' | 'session' | null>(null);

	const totalPages = $derived(feed ? Math.max(1, Math.ceil(feed.matched / PAGE_SIZE)) : 1);

	// Windowed pager: first, last, current ±1, with ellipsis gaps.
	const pageList = $derived.by(() => {
		const wanted = [1, pageNum - 1, pageNum, pageNum + 1, totalPages];
		const pages = [...new Set(wanted)]
			.filter((p) => p >= 1 && p <= totalPages)
			.sort((a, b) => a - b);
		const out: (number | '…')[] = [];
		let prev = 0;
		for (const p of pages) {
			if (p - prev > 1) out.push('…');
			out.push(p);
			prev = p;
		}
		return out;
	});

	// Abort superseded queries and recheck after decoding so stale responses
	// cannot replace the results of a newer filter or page selection.
	let feedAbort: AbortController | null = null;

	// Takes the target page explicitly (not pageNum) so the filter $effect
	// doesn't track pageNum and re-fire on page navigation.
	async function loadFeed(p: number) {
		feedAbort?.abort();
		const ctrl = new AbortController();
		feedAbort = ctrl;
		loading = true;
		failure = null;
		try {
			const q = filter.params();
			q.set('limit', String(PAGE_SIZE));
			q.set('offset', String((p - 1) * PAGE_SIZE));
			const res = await fetch(memberURL(`/api/activities/feed?${q}`, data.member), {
				signal: AbortSignal.any([ctrl.signal, AbortSignal.timeout(20_000)])
			});
			if (ctrl.signal.aborted) return;
			if (res.status === 401) {
				items = [];
				feed = null;
				failure = 'session';
				return;
			}
			if (!res.ok) throw new Error();
			const next: Feed = await res.json();
			if (ctrl.signal.aborted) return;
			items = next.activities;
			feed = next;
		} catch {
			if (!ctrl.signal.aborted) failure = 'request';
		} finally {
			if (!ctrl.signal.aborted) loading = false;
		}
	}

	onDestroy(() => {
		clearTimeout(debounceTimer);
		feedAbort?.abort();
	});

	function goToPage(p: number) {
		if (p < 1 || p > totalPages || p === pageNum) return;
		pageNum = p;
		loadFeed(p);
		window.scrollTo(0, 0);
	}

	// Re-query (reset to page 1) whenever a filter or sort changes. Text-input
	// filters (dates, ranges) arrive via the debounced counter.
	$effect(() => {
		void filter.immediateKey;
		void debounced;
		pageNum = 1;
		untrack(() => loadFeed(1));
	});

	// ---- upload ----
	let dragOver = $state(false);
	let uploading = $state(false);
	let useSportHint = $state(false);
	let uploadError = $state<string | null>(null);
	let uploadOk = $state<string | null>(null);
	let fileInput = $state<HTMLInputElement | null>(null);

	async function uploadFiles(files: FileList | null) {
		if (uploading || !files?.length) return;
		uploading = true;
		uploadError = null;
		uploadOk = null;
		let imported = 0;
		try {
			for (const file of Array.from(files)) {
				const fd = new FormData();
				fd.append('file', file);
				if (useSportHint) fd.set('type_hint', running ? 'run' : 'ride');
				const res = await fetch('/api/activities/upload', { method: 'POST', body: fd });
				if (!res.ok) {
					uploadError = `${file.name}: ${(await res.text()).trim() || res.statusText}`;
					break;
				}
				imported++;
			}
			if (imported > 0) {
				uploadOk = `Imported ${imported} file${imported > 1 ? 's' : ''}.`;
				pageNum = 1;
				await loadFeed(1);
				await refreshAll();
			}
		} catch (e) {
			uploadError = (e as Error).message;
		} finally {
			uploading = false;
		}
	}

	function onDrop(e: DragEvent) {
		e.preventDefault();
		dragOver = false;
		uploadFiles(e.dataTransfer?.files ?? null);
	}
</script>

<section class="space-y-4 max-md:space-y-3">
	<header class="flex items-center justify-between gap-4 max-md:flex-wrap">
		<div>
			<h1 class="page-title">
				{m.activities_title()}
			</h1>
			{#if feed}
				<p class="mt-1 text-sm text-zinc-400">
					{#if filter.active}
						{m.activity_list_filtered({ matched: feed.matched, total: feed.total })}
					{:else}
						{feed.total === 1
							? m.overview_one_activity()
							: m.overview_activity_count({ count: feed.total })}
					{/if}
				</p>
			{/if}
		</div>
		{#if !data.member}
			<a
				href={sportHref('/review')}
				class="inline-flex min-h-11 items-center gap-1 text-xs font-semibold text-accent-300 hover:underline"
			>
				{m.activity_review_queue()}
				<Icon name="chevron" size={14} />
			</a>
		{/if}
	</header>
	<FilterSheet
		active={filter.active || filter.sort !== 'date_desc'}
		reset={() => {
			filter.clear();
			filter.sort = 'date_desc';
		}}
	>
		{#snippet toolbar()}
			{#if !data.member}
				<div class="flex flex-wrap items-center gap-2">
					<a href={sportHref('/activities/new')} class="action">
						{m.activity_new()}
					</a>
					<button
						type="button"
						disabled={uploading}
						onclick={() => fileInput?.click()}
						class="action action-primary"
					>
						<Icon name="upload" size={16} />{uploading
							? m.activity_uploading()
							: m.activity_upload_files()}
					</button>
				</div>
			{/if}
		{/snippet}
		<ActivityFilterBar {filter} facets={feed?.facets ?? null} member={data.member?.username} />
	</FilterSheet>

	{#if !data.member}
		<div
			role="button"
			tabindex="0"
			ondragover={(e) => {
				e.preventDefault();
				dragOver = true;
			}}
			ondragleave={() => (dragOver = false)}
			ondrop={onDrop}
			onclick={() => !uploading && fileInput?.click()}
			aria-disabled={uploading}
			onkeydown={(event) => {
				if (event.key !== 'Enter' && event.key !== ' ') return;
				event.preventDefault();
				if (!uploading) fileInput?.click();
			}}
			class="cursor-pointer rounded-lg max-md:hidden border-2 border-dashed px-5 py-6 text-center text-sm transition-colors {dragOver
				? 'border-accent-500 bg-accent-500/10 text-accent-200'
				: 'border-zinc-700 bg-zinc-900/30 text-zinc-400 hover:border-zinc-600'}"
		>
			Drag &amp; drop <code>.gpx</code>, <code>.tcx</code> or <code>.fit</code> files here (multiple
			supported), or click to browse.
			<input
				bind:this={fileInput}
				type="file"
				accept=".gpx,.tcx,.fit"
				multiple
				class="hidden"
				onchange={async (event) => {
					const input = event.currentTarget;
					await uploadFiles(input.files);
					input.value = '';
				}}
			/>
		</div>

		<label class="flex min-h-11 items-center gap-2 text-sm text-quiet">
			<input type="checkbox" bind:checked={useSportHint} />
			{m.sport_upload_hint()}
		</label>

		{#if uploadError}
			<div
				role="alert"
				class="rounded border border-red-700/50 bg-red-950/30 px-3 py-2 text-xs wrap-anywhere text-red-300"
			>
				{uploadError}
			</div>
		{/if}
		{#if uploadOk}
			<div
				role="status"
				class="rounded border border-emerald-700/50 bg-emerald-950/30 px-3 py-2 text-xs text-emerald-300"
			>
				{uploadOk}
			</div>
		{/if}
	{/if}

	{#if failure}
		<div class="surface state-panel flex flex-wrap items-center justify-between gap-2">
			<p role="alert">
				{failure === 'session' ? m.activities_session_expired() : m.activities_load_failed()}
			</p>
			{#if failure === 'session'}
				<a class="action action-primary" href={signInURL(page.url)} data-sveltekit-reload>
					{m.menu_signin()}
				</a>
			{:else}
				<button class="action" type="button" onclick={() => loadFeed(pageNum)}>
					{m.community_retry()}
				</button>
			{/if}
		</div>
	{:else if loading && items.length === 0}
		<p class="surface state-panel" role="status">{m.ride_loading()}</p>
	{:else if items.length === 0}
		<div class="surface state-panel flex flex-wrap items-center justify-between gap-2">
			<p>{filter.active ? m.activities_no_matches() : m.activities_empty()}</p>
			{#if filter.active}
				<button class="action" type="button" onclick={() => filter.clear()}>
					{m.activities_empty_filters()}
				</button>
			{/if}
		</div>
	{:else}
		<ActivityList {items} {loading} member={data.member} />

		{#if feed && totalPages > 1}
			<nav class="mt-3 flex flex-wrap items-center justify-center gap-1" aria-label="Pagination">
				<button
					type="button"
					onclick={() => goToPage(pageNum - 1)}
					disabled={pageNum === 1}
					class="rounded px-3 py-1.5 text-sm text-zinc-300 hover:text-accent-300 disabled:opacity-40 disabled:hover:text-zinc-300"
				>
					‹ Prev
				</button>
				{#each pageList as p, i (i)}
					{#if p === '…'}
						<span class="px-2 text-sm text-quiet">…</span>
					{:else}
						<button
							type="button"
							onclick={() => goToPage(p)}
							aria-current={p === pageNum ? 'page' : undefined}
							class="min-h-10 min-w-9 rounded-lg px-2 py-1.5 text-sm tabular-nums {p === pageNum
								? 'bg-accent-500 font-medium text-on-accent'
								: 'text-zinc-300 hover:bg-zinc-800'}"
						>
							{p}
						</button>
					{/if}
				{/each}
				<button
					type="button"
					onclick={() => goToPage(pageNum + 1)}
					disabled={pageNum === totalPages}
					class="rounded px-3 py-1.5 text-sm text-zinc-300 hover:text-accent-300 disabled:opacity-40 disabled:hover:text-zinc-300"
				>
					Next ›
				</button>
			</nav>
			<p class="mt-2 text-center text-xs text-zinc-500">
				{(pageNum - 1) * PAGE_SIZE + 1}–{Math.min(pageNum * PAGE_SIZE, feed.matched)} of {feed.matched}
			</p>
		{/if}
	{/if}
</section>
