<script lang="ts">
	import { m } from '#lib/paraglide/messages.js';
	import { refreshAll } from '$app/navigation';
	import { memberURL } from '#lib/member.js';
	import ActivityMap from '#lib/components/ActivityMap.svelte';
	import type { PageData } from './$types';

	let { data }: { data: PageData } = $props();

	const a = $derived(data.activity);
	const coordinates = $derived(data.stream?.coordinates ?? []);
	const track = $derived(data.mapTrack);
</script>

<svelte:head
	><title
		>{m.detail_section_route()} · {a.title ||
			(a.type === 'run' ? m.sport_run_activity : m.ride_activity)()}</title
	></svelte:head
>

<section class="flex min-h-[min(25rem,75dvh)] flex-col gap-3">
	<header class="flex items-center justify-between gap-4">
		<div class="min-w-0">
			<a
				href={memberURL(`/activities/${a.id}`, data.activityOwner)}
				class="inline-flex min-h-11 items-center text-sm wrap-anywhere text-accent-300 hover:underline"
			>
				← {a.title || (a.type === 'run' ? m.sport_run_activity : m.ride_activity)()}
			</a>
			<h1 class="page-title">{m.detail_section_route()}</h1>
		</div>
		{#if a.type === 'ride' && track.length > 1}
			<a class="action shrink-0" href={memberURL(`/activities/${a.id}/replay`, data.activityOwner)}
				>{m.ride_replay()}</a
			>
		{/if}
	</header>

	{#if coordinates.length > 0}
		<div class="h-[clamp(15rem,65dvh,48rem)]">
			{#key a.id}
				<ActivityMap {coordinates} {track} heightClass="h-full" />
			{/key}
		</div>
	{:else if data.streamStatus === 'error'}
		<div class="surface state-panel flex flex-wrap items-center justify-between gap-2">
			<p role="alert">{m.activity_stream_failed()}</p>
			<button type="button" class="action" onclick={() => refreshAll()}>
				{m.community_retry()}
			</button>
		</div>
	{:else}
		<p class="surface state-panel">{m.detail_map_no_track()}</p>
	{/if}
</section>
