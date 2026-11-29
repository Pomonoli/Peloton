<script lang="ts">
	import StreamChart from '#lib/components/StreamChart.svelte';
	import { refreshAll } from '$app/navigation';
	import { memberURL } from '#lib/member.js';
	import { m } from '#lib/paraglide/messages.js';
	import { buildSeries } from '../streamSeries';
	import type { PageData } from './$types';

	let { data }: { data: PageData } = $props();

	const a = $derived(data.activity);
	// Prefer the per-channel-merged stream (best field from best source) when the
	// activity has multiple sources; fall back to the single primary stream.
	const stream = $derived(data.mergedStream ?? data.stream);
	const isMerged = $derived(!!data.mergedStream);
	const provenance = $derived(data.mergedProvenance ?? []);
	const offsets = $derived(stream?.offsets ?? []);
	const series = $derived(buildSeries(stream, a.type === 'run'));

	// One uPlot sync group so the hover cursor aligns across all stacked panels.
	const syncKey = $derived(`streams-${a.id}`);
</script>

<svelte:head
	><title
		>{m.activity_streams_title()} · {a.title ||
			(a.type === 'run' ? m.sport_run_activity : m.ride_activity)()}</title
	></svelte:head
>

<section class="space-y-3">
	<header>
		<a
			href={memberURL(`/activities/${a.id}`, data.activityOwner)}
			class="inline-flex min-h-11 items-center text-sm wrap-anywhere text-accent-300 hover:underline"
			>← {a.title || (a.type === 'run' ? m.sport_run_activity : m.ride_activity)()}</a
		>
		<h1 class="page-title">{m.activity_streams_title()}</h1>
	</header>

	{#if isMerged && provenance.length > 0}
		<div class="flex flex-wrap items-center gap-1 text-xs text-zinc-500">
			<span class="rounded bg-accent-500/15 px-1.5 py-0.5 text-accent-300">merged</span>
			<span>best channel from each source:</span>
			{#each provenance as p (p.channel)}
				<span class="rounded bg-zinc-800 px-1.5 py-0.5 text-zinc-300"
					>{p.channel} ← {p.provider}</span
				>
			{/each}
		</div>
	{/if}

	{#if series.length > 0}
		<div class="min-w-0 space-y-3">
			{#each series as s (s.label)}
				<section class="surface min-w-0 p-3">
					<h2 class="section-title mb-1">
						{s.label}{s.unit ? ` (${s.unit})` : ''}
					</h2>
					<StreamChart {offsets} series={[s]} height={180} {syncKey} />
				</section>
			{/each}
		</div>
	{:else if data.streamStatus === 'error'}
		<div class="surface state-panel flex flex-wrap items-center justify-between gap-2">
			<p role="alert">{m.activity_stream_failed()}</p>
			<button type="button" class="action" onclick={() => refreshAll()}>
				{m.community_retry()}
			</button>
		</div>
	{:else}
		<p class="surface state-panel">{m.activity_stream_empty()}</p>
	{/if}
</section>
