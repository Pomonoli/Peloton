<script lang="ts">
	import { APP_NAME } from '$app/env/public';
	import SportIcon from '#lib/components/SportIcon.svelte';
	import { formatDistance, formatDuration, formatRelativeDate, formatSpeed } from '#lib/format.js';
	import { m } from '#lib/paraglide/messages.js';

	let { data } = $props();

	type Card = { id: string; username: string; display_name: string; avatar_url: string };
	type Activity = {
		id: string;
		title: string;
		type: string;
		discipline: string;
		start_time: string;
		distance_m: number | null;
		elevation_gain_m: number | null;
		elapsed_duration_s: number;
		moving_duration_s?: number;
		description?: string;
		start_place?: string;
		start_location_redacted?: boolean;
		avg_hr?: number | null;
		max_hr?: number | null;
		avg_power?: number | null;
		avg_speed_mps?: number | null;
		visible_categories?: string[];
	};

	let activity = $state<Activity | null>(null);
	let owner = $state<Card | null>(null);
	let error = $state<string | null>(null);

	async function load(token: string, signal: AbortSignal) {
		try {
			const res = await fetch(`/api/shared/${encodeURIComponent(token)}`, { signal });
			if (signal.aborted) return;
			if (res.status === 404) {
				error = 'This link is invalid or has been revoked.';
				return;
			}
			if (!res.ok) throw new Error((await res.text()).trim());
			const body = await res.json();
			if (signal.aborted) return;
			activity = body.activity;
			owner = body.owner;
		} catch (e) {
			if (!signal.aborted) error = (e as Error).message;
		}
	}

	const can = (c: string) => activity?.visible_categories?.includes(c) ?? false;

	$effect(() => {
		const token = data.token;
		const request = new AbortController();
		activity = owner = error = null;
		void load(token, request.signal);
		return () => request.abort();
	});
</script>

<svelte:head><title>Shared activity · {APP_NAME}</title></svelte:head>

<div class="mx-auto max-w-2xl px-4 py-6">
	{#if error}
		<div class="rounded-lg border border-dashed p-8 text-center text-sm text-zinc-400">{error}</div>
	{:else if activity}
		<div class="mb-3 text-xs uppercase tracking-wide text-zinc-500">Shared activity</div>
		<header class="mb-4 flex items-center gap-3">
			<SportIcon type={activity.type} size={28} />
			<div class="min-w-0">
				<h1 class="page-title">{activity.title || 'Untitled'}</h1>
				<div class="text-sm wrap-anywhere text-zinc-400">
					{#if owner}by {owner.display_name || owner.username} ·
					{/if}{formatRelativeDate(activity.start_time)}
					{#if activity.start_place && can('location')}
						· {activity.start_place}{:else if activity.start_location_redacted && can('location')}
						· <span title="The owner hid this start location">📍 hidden</span>{/if}
				</div>
			</div>
		</header>

		{#if activity.description && can('summary')}
			<p class="mb-4 text-sm wrap-anywhere whitespace-pre-line text-zinc-300">
				{activity.description}
			</p>
		{/if}

		<div class="surface grid grid-cols-2 gap-2.5 p-3 sm:grid-cols-3 sm:gap-4 sm:p-4">
			<div>
				<div class="text-xs text-zinc-400">Distance</div>
				<div class="metric-value text-base font-semibold sm:text-lg">
					{formatDistance(activity.distance_m ?? 0)}
				</div>
			</div>
			<div>
				<div class="text-xs text-zinc-400">{m.ride_elapsed()}</div>
				<div class="metric-value text-base font-semibold sm:text-lg">
					{formatDuration(activity.elapsed_duration_s)}
				</div>
			</div>
			<div>
				<div class="text-xs text-zinc-400">{m.col_moving()}</div>
				<div class="metric-value text-base font-semibold sm:text-lg">
					{formatDuration(activity.moving_duration_s)}
				</div>
			</div>
			{#if activity.avg_speed_mps != null && can('pace_speed')}
				<div>
					<div class="text-xs text-zinc-400">{m.col_average_speed()}</div>
					<div class="metric-value text-base font-semibold sm:text-lg">
						{formatSpeed(activity.avg_speed_mps)}
					</div>
				</div>
			{/if}
			{#if activity.elevation_gain_m}<div>
					<div class="text-xs text-zinc-400">Elevation</div>
					<div class="metric-value text-base font-semibold sm:text-lg">
						{Math.round(activity.elevation_gain_m)} m
					</div>
				</div>{/if}
			{#if can('hr') && activity.avg_hr}<div>
					<div class="text-xs text-zinc-400">Avg HR</div>
					<div class="metric-value text-base font-semibold sm:text-lg">{activity.avg_hr} bpm</div>
				</div>{/if}
			{#if can('power') && activity.avg_power}<div>
					<div class="text-xs text-zinc-400">Avg Power</div>
					<div class="metric-value text-base font-semibold sm:text-lg">{activity.avg_power} W</div>
				</div>{/if}
		</div>

		<p class="mt-6 text-center text-xs text-zinc-500">
			Powered by <a href="/" class="hover:underline">{APP_NAME}</a>
		</p>
	{:else}
		<p class="text-sm text-zinc-400">Loading…</p>
	{/if}
</div>
