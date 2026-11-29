<script lang="ts">
	import { sportHref } from '#lib/sport.js';
	import { APP_NAME } from '$app/env/public';
	import { onMount } from 'svelte';
	import SportIcon from '#lib/components/SportIcon.svelte';
	import { formatDateOnly } from '#lib/format.js';
	import { m } from '#lib/paraglide/messages.js';

	// Confidence-band review queue (brief §7.3): medium-confidence merges the
	// matcher flagged. The user confirms ("looks right" → clear flag) or opens
	// the activity to split it. Possible duplicates (kind "duplicate") are
	// merged or kept apart for good.
	type Item = {
		id: string;
		title: string;
		type: string;
		start_time: string;
		match_confidence: string;
		kind?: string;
		duplicate_of?: string;
	};

	const itemKey = (i: Item) => `${i.id}:${i.duplicate_of ?? ''}`;

	let items = $state<Item[]>([]);
	let loaded = $state(false);
	let loadFailed = $state(false);
	let updateFailed = $state(false);
	let busy = $state<string | null>(null);

	async function load() {
		loaded = false;
		loadFailed = false;
		try {
			const res = await fetch('/api/review-queue');
			if (!res.ok) throw new Error();
			items = (await res.json()).items ?? [];
		} catch {
			loadFailed = true;
		} finally {
			loaded = true;
		}
	}
	onMount(load);

	async function post(it: Item, url: string, body: object) {
		if (busy) return;
		const key = itemKey(it);
		busy = key;
		updateFailed = false;
		try {
			const res = await fetch(url, {
				method: 'POST',
				headers: { 'content-type': 'application/json' },
				body: JSON.stringify(body)
			});
			if (!res.ok) throw new Error();
			if (url === '/api/activities/merge') {
				await load();
			} else {
				items = items.filter((i) => itemKey(i) !== key);
			}
		} catch {
			updateFailed = true;
		} finally {
			busy = null;
		}
	}

	const confirm = (it: Item) => post(it, `/api/activities/${it.id}/reviewed`, {});
	const keepBoth = (it: Item) =>
		post(it, `/api/activities/${it.id}/reviewed`, { duplicate_of: it.duplicate_of });
	const merge = (it: Item) =>
		post(it, '/api/activities/merge', { activity_a: it.duplicate_of, activity_b: it.id });
</script>

<svelte:head><title>Review · {APP_NAME}</title></svelte:head>

<div class="mx-auto max-w-3xl">
	<a
		href={sportHref('/activities')}
		class="inline-flex min-h-11 items-center text-sm text-accent-300 hover:underline"
	>
		← {m.nav_activities()}
	</a>
	<h1 class="mb-1 page-title">{m.activity_review_queue()}</h1>
	<p class="mb-6 text-sm text-zinc-500">
		Activities the merge engine combined from multiple sources with only medium confidence. Confirm
		the ones that look right, or open an activity to split a wrong merge.
	</p>

	{#if !loaded}
		<p class="surface state-panel" role="status">{m.ride_loading()}</p>
	{:else if loadFailed}
		<div class="surface state-panel flex flex-wrap items-center justify-between gap-2">
			<p role="alert">{m.review_load_failed()}</p>
			<button type="button" class="action" onclick={load}>{m.community_retry()}</button>
		</div>
	{:else if items.length === 0}
		<p class="surface state-panel">{m.review_empty()}</p>
	{:else}
		{#if updateFailed}
			<p class="mb-2 surface state-panel text-red-300" role="alert">{m.review_update_failed()}</p>
		{/if}
		<ul class="space-y-2">
			{#each items as it (itemKey(it))}
				<li class="flex items-center gap-3 surface p-3 max-md:flex-wrap">
					<SportIcon type={it.type} size={18} />
					<div class="min-w-0 flex-1">
						<a
							href={sportHref(`/activities/${it.id}`)}
							class="font-medium wrap-anywhere text-zinc-200 hover:text-accent-300"
						>
							{it.title || 'Untitled activity'}
						</a>
						<div class="text-xs text-quiet">{formatDateOnly(it.start_time)}</div>
						{#if it.kind === 'duplicate'}
							<div class="text-xs text-zinc-500">
								{m.review_dup_hint()}
								<a href={sportHref(`/activities/${it.duplicate_of}`)} class="hover:text-accent-300"
									>{m.review_dup_other()}</a
								>
							</div>
						{/if}
					</div>
					{#if it.kind === 'duplicate'}
						<span class="rounded bg-sky-500/15 px-1.5 py-0.5 text-xs text-sky-300"
							>{m.review_dup_label()}</span
						>
						<button
							type="button"
							onclick={() => keepBoth(it)}
							disabled={busy !== null}
							class="rounded border border-zinc-700 px-2 py-1 text-xs text-zinc-300 hover:border-accent-500 disabled:opacity-50"
						>
							{m.review_dup_keep()}
						</button>
						<button
							type="button"
							onclick={() => merge(it)}
							disabled={busy !== null}
							class="rounded bg-accent-600 px-2 py-1 text-xs font-medium text-on-accent hover:bg-accent-500 disabled:opacity-50"
						>
							{busy === itemKey(it) ? '…' : m.review_dup_merge()}
						</button>
					{:else}
						<span class="rounded bg-amber-500/15 px-1.5 py-0.5 text-xs text-amber-300">medium</span>
						<a
							href={sportHref(`/activities/${it.id}/manage`)}
							class="rounded border border-zinc-700 px-2 py-1 text-xs text-zinc-300 hover:border-accent-500"
						>
							Inspect
						</a>
						<button
							type="button"
							onclick={() => confirm(it)}
							disabled={busy !== null}
							class="rounded bg-accent-600 px-2 py-1 text-xs font-medium text-on-accent hover:bg-accent-500 disabled:opacity-50"
						>
							{busy === itemKey(it) ? '…' : 'Looks right'}
						</button>
					{/if}
				</li>
			{/each}
		</ul>
	{/if}
</div>
