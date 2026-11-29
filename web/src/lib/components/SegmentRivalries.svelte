<script lang="ts">
	import { activeSport } from '#lib/sport.js';
	import MetricReadout from '#lib/components/MetricReadout.svelte';
	import type { Snippet } from 'svelte';
	import Icon from './Icon.svelte';
	import { SvelteURLSearchParams } from 'svelte/reactivity';
	import {
		formatDateOnly,
		formatDistanceEffort,
		formatDuration,
		formatSpeedKmh
	} from '#lib/format.js';
	import { memberURL, type MemberView } from '#lib/member.js';
	import { m } from '#lib/paraglide/messages.js';
	import {
		alignEffortHistory,
		rivalryFrom,
		segmentSpeedRange,
		type HistoryEffort,
		type RivalryPeriod
	} from '#lib/segment-rivalries.js';
	import StreamChart from './StreamChart.svelte';
	import SegmentMetadata from './SegmentMetadata.svelte';

	let {
		id,
		distanceM,
		member,
		children
	}: {
		id: string;
		distanceM: number;
		member: MemberView | null;
		children: Snippet<[Snippet<[boolean, () => void]>, Snippet]>;
	} = $props();

	interface Entry {
		rank: number;
		user_id: string;
		display_name: string;
		elapsed_s: number;
		average_speed_kmh: number | null;
		effort_count: number;
		start_time: string;
		activity_id: string;
	}

	const running = activeSport() === 'run';
	const pageSize = 20;
	const previewSize = 3;
	const boardFetchSize = 200;
	const historySize = 200;
	let period = $state<RivalryPeriod>('all');
	let board = $state.raw<Entry[]>([]);
	let visibleCount = $state(pageSize);
	let loading = $state(true);
	let boardError = $state(false);
	let boardRetry = $state(0);
	let historyRetry = $state(0);
	let histories = $state.raw<HistoryEffort[][]>([]);
	let historyError = $state(false);
	let historyLoading = $state(false);
	let hidden = $state.raw<string[]>([]);
	let hovered = $state<number | null>(null);

	const from = $derived(rivalryFrom(period, new Date()));
	const boardURL = $derived(
		memberURL(`/api/segments/${id}/leaderboard?limit=${boardFetchSize}`, member)
	);
	const chart = $derived(alignEffortHistory(histories, distanceM, running));
	// eslint-disable-next-line svelte/prefer-svelte-reactivity -- stable color allocation is independent of effects
	const colorsByRider = new Map<string, string>();
	function riderColor(uid: string) {
		const existing = colorsByRider.get(uid);
		if (existing) return existing;
		const index = colorsByRider.size;
		const hue = (index * 137.508 + 205) % 360;
		const color = index < 6 ? `var(--plot-rider-${index + 1})` : `hsl(${hue} 65% 51%)`;
		colorsByRider.set(uid, color);
		return color;
	}
	const riders = $derived(
		board.map((entry, index) => ({
			entry,
			color: riderColor(entry.user_id),
			values: chart.values[index] ?? [],
			times: chart.times[index] ?? []
		}))
	);
	const visible = $derived(riders.filter(({ entry }) => !hidden.includes(entry.user_id)));
	const series = $derived(
		visible.map(({ entry, color, values }) => ({ label: entry.display_name, color, values }))
	);
	const hoverIndex = $derived(hovered === null ? -1 : chart.offsets.indexOf(hovered));

	$effect(() => {
		const url = boardURL;
		const cutoff = from;
		void boardRetry;
		const controller = new AbortController();
		loading = true;
		boardError = false;
		visibleCount = pageSize;
		board = [];
		hidden = [];
		hovered = null;
		void (async () => {
			try {
				const entries: Entry[] = [];
				for (let offset = 0; ; offset += boardFetchSize) {
					const params = new SvelteURLSearchParams({ offset: String(offset) });
					if (cutoff) params.set('from', cutoff);
					const response = await fetch(`${url}&${params}`, { signal: controller.signal });
					if (!response.ok) throw new Error();
					const page: { entries: Entry[] } = await response.json();
					if (controller.signal.aborted) return;
					entries.push(...page.entries);
					if (page.entries.length < boardFetchSize) break;
				}
				board = entries;
			} catch {
				if (!controller.signal.aborted) boardError = true;
			} finally {
				if (!controller.signal.aborted) loading = false;
			}
		})();
		return () => controller.abort();
	});

	let cachedScope = '';
	// eslint-disable-next-line svelte/prefer-svelte-reactivity -- results are published together after the workers settle
	const cache = new Map<string, HistoryEffort[]>();
	$effect(() => {
		const entries = board;
		const segmentId = id;
		const cutoff = from;
		void historyRetry;
		const scope = `${segmentId}/${cutoff ?? ''}`;
		if (scope !== cachedScope) cache.clear();
		cachedScope = scope;
		histories = [];
		historyError = false;
		historyLoading = entries.length > 0;
		if (!entries.length) return;
		const controller = new AbortController();
		let next = 0;
		async function worker() {
			while (!controller.signal.aborted && next < entries.length) {
				const uid = entries[next++]!.user_id;
				if (cache.has(uid)) continue;
				const params = new SvelteURLSearchParams({
					user_id: uid,
					limit: String(historySize),
					valid_only: 'true'
				});
				if (cutoff) params.set('from', cutoff);
				try {
					const response = await fetch(`/api/segments/${segmentId}/efforts?${params}`, {
						signal: controller.signal
					});
					if (!response.ok) throw new Error();
					const { efforts } = (await response.json()) as { efforts: HistoryEffort[] };
					if (!controller.signal.aborted) cache.set(uid, efforts);
				} catch {
					if (!controller.signal.aborted) historyError = true;
				}
			}
		}
		void Promise.all(Array.from({ length: Math.min(4, entries.length) }, worker)).then(() => {
			if (!controller.signal.aborted) {
				histories = entries.map(({ user_id }) => cache.get(user_id) ?? []);
				historyLoading = false;
			}
		});
		return () => controller.abort();
	});

	function toggle(uid: string) {
		hidden = hidden.includes(uid) ? hidden.filter((id) => id !== uid) : [...hidden, uid];
	}
</script>

{#snippet leaderboard(compact: boolean, showLeaderboard: () => void)}
	<section class="surface space-y-3 p-3 sm:p-4">
		<div class="flex flex-wrap items-end justify-between gap-2">
			<div>
				<h2 class="section-title">{(running ? m.segment_local_record : m.segment_local_kom)()}</h2>
				{#if !compact}<p class="text-sm text-quiet">{m.segment_leaderboard_intro()}</p>{/if}
			</div>
			{#if compact}
				{#if board.length}
					<button
						type="button"
						class="inline-flex min-h-11 items-center gap-1 text-xs font-semibold text-accent-300 hover:underline"
						onclick={showLeaderboard}
						>{m.overview_view_all()} <Icon name="chevron" size={14} /></button
					>
				{/if}
			{:else}
				{@render periodPicker()}
			{/if}
		</div>

		{#if board.length}
			<div class="table-scroll rounded-lg border border-zinc-800">
				<table class="data-table leaderboard-table w-full text-xs sm:text-sm" class:compact>
					<thead class="bg-panel text-xs text-quiet">
						<tr>
							<th scope="col" class="px-1.5 py-2 text-left sm:px-3"
								>{m.segment_leaderboard_rank()}</th
							>
							<th scope="col" class="px-1.5 py-2 text-left sm:px-3"
								>{(running ? m.sport_runner : m.segment_leaderboard_rider)()}</th
							>
							<th scope="col" class="px-1.5 py-2 text-right sm:px-3">{m.detail_label_time()}</th>
							<th scope="col" class="px-1.5 py-2 text-right sm:px-3"
								>{(running ? m.sport_pace : m.segment_speed_column)()}</th
							>
							<th scope="col" class="attempt-count px-1.5 py-2 text-right sm:px-3"
								>{m.segment_attempts()}</th
							>
							<th scope="col" class="px-1.5 py-2 text-right sm:px-3"
								>{m.segment_leaderboard_date()}</th
							>
						</tr>
					</thead>
					<tbody class="divide-y divide-zinc-800">
						{#each board.slice(0, compact ? previewSize : visibleCount) as entry (entry.user_id)}
							<tr class:leading-rider={entry.rank === 1}>
								<td class="numeric px-1.5 py-2 sm:px-3">
									<span class="rank" class:rank-first={entry.rank === 1}>
										{entry.rank}
									</span>
								</td>
								<td
									class="name-cell px-1.5 py-2 sm:px-3"
									class:font-semibold={entry.elapsed_s === board[0]?.elapsed_s}
								>
									<span class="table-name" title={entry.display_name}>
										{#if entry.rank === 1}
											<Icon name="crown" size={13} class="mr-0.5 inline text-accent-300" />
										{/if}
										<span class="rider-marker" style:background={riderColor(entry.user_id)}></span>
										{entry.display_name}
									</span>
									<div class="text-[0.6875rem] text-quiet" class:row-attempts={!compact}>
										<SegmentMetadata attempts={entry.effort_count} />
									</div>
								</td>
								<td class="numeric px-1.5 py-2 sm:px-3">{formatDuration(entry.elapsed_s)}</td>
								<td class="numeric px-1.5 py-2 sm:px-3"
									>{formatSpeedKmh(entry.average_speed_kmh)}</td
								>
								<td class="numeric attempt-count px-1.5 py-2 sm:px-3">
									<div class="flex justify-end">
										<SegmentMetadata attempts={entry.effort_count} />
									</div>
								</td>
								<td class="numeric result-date px-1.5 py-2 sm:px-3">
									<a
										href={memberURL(`/activities/${entry.activity_id}`, member)}
										class="text-accent-300 hover:underline">{formatDateOnly(entry.start_time)}</a
									>
								</td>
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
			{#if !compact && visibleCount < board.length}
				<button
					type="button"
					class="min-h-10 text-sm text-accent-300 hover:underline"
					onclick={() => (visibleCount += pageSize)}
					>{(running ? m.segment_load_more_runners : m.segment_leaderboard_next)()}</button
				>
			{/if}
		{:else if loading}
			<p role="status" class="text-sm text-quiet">{m.ride_loading()}</p>
		{:else if boardError}
			<p role="status" class="text-sm text-quiet">
				{(running ? m.segment_local_record_failed : m.segment_leaderboard_failed)()}
			</p>
			<button
				type="button"
				class="min-h-10 text-sm text-accent-300 hover:underline"
				onclick={() => (boardRetry += 1)}>{m.community_retry()}</button
			>
		{:else}
			<p class="text-sm text-quiet">{m.segment_leaderboard_empty()}</p>
		{/if}
	</section>
{/snippet}

{#snippet history()}
	{#if board.length}
		<section class="surface space-y-2 p-3 sm:p-4">
			<header class="flex flex-wrap items-center justify-between gap-2">
				<h2 class="section-title">{m.segment_rivalry_history()}</h2>
				{@render periodPicker()}
			</header>
			{#if historyError}
				<p role="status" class="text-sm text-quiet">{m.segment_rivalry_history_failed()}</p>
				<button
					type="button"
					onclick={() => (historyRetry += 1)}
					class="min-h-10 text-sm text-accent-300 hover:underline">{m.community_retry()}</button
				>
			{/if}
			{#if historyLoading}
				<p role="status" class="text-sm text-quiet">{m.ride_loading()}</p>
			{:else if chart.offsets.length}
				{#if board.some((entry) => entry.effort_count > historySize)}
					<p class="text-xs text-quiet">
						{(running ? m.segment_history_limit_run : m.segment_rivalry_history_limit)({
							count: historySize
						})}
					</p>
				{/if}
				{#if series.length}
					<StreamChart
						offsets={chart.offsets}
						{series}
						height={220}
						calendar
						legend={false}
						yAxis={{
							label: running ? m.sport_pace_scale() : m.segment_speed_axis(),
							unit: running ? 'min/km' : 'km/h',
							range: segmentSpeedRange
						}}
						onHover={(time) => (hovered = time)}
					/>
				{/if}
				{#if hovered !== null && visible.some(({ times }) => times[hoverIndex] != null)}
					<p class="text-xs text-quiet">{formatDateOnly(new Date(hovered * 1000).toISOString())}</p>
				{/if}
				<div
					role="group"
					aria-label={(running ? m.segment_history_legend_run : m.segment_history_legend)()}
					class="flex max-h-36 flex-wrap gap-x-2 overflow-y-auto"
				>
					{#each riders as { entry, color, times } (entry.user_id)}
						<button
							type="button"
							aria-pressed={!hidden.includes(entry.user_id)}
							onclick={() => toggle(entry.user_id)}
							class="flex min-h-9 items-center gap-1.5 rounded-lg px-2 text-xs aria-pressed:bg-zinc-800"
						>
							<span class="size-2 shrink-0 rounded-full" style:background={color}></span>
							{entry.display_name}
							{#if !hidden.includes(entry.user_id) && times[hoverIndex] != null}<span
									><MetricReadout
										value={formatDistanceEffort(distanceM, times[hoverIndex])}
									/></span
								>{/if}
						</button>
					{/each}
				</div>
			{:else if !historyError}
				<p class="text-sm text-quiet">{m.segment_leaderboard_empty()}</p>
			{/if}
		</section>
	{/if}
{/snippet}

{#snippet periodPicker()}
	<label class="flex items-center gap-2 text-sm">
		{m.segment_rivalry_period()}
		<select bind:value={period} class="field">
			<option value="all">{m.segment_rivalry_all()}</option>
			<option value="year">{m.segment_rivalry_year()}</option>
			<option value="recent">{m.segment_rivalry_recent()}</option>
		</select>
	</label>
{/snippet}

{@render children(leaderboard, history)}

<style>
	@media (width < 25rem) {
		.result-date {
			white-space: normal;
		}
	}

	.leading-rider {
		background: var(--surface-inset);
	}

	.rank {
		display: inline-flex;
		align-items: center;
		gap: 0.2rem;
		border-radius: 0.3rem;
		padding-inline: 0.25rem;
	}

	.rank-first {
		background: var(--warning-surface);
		color: var(--warning-strong);
		font-weight: 750;
	}

	.rider-marker {
		display: inline-block;
		width: 0.45rem;
		height: 0.45rem;
		margin-inline-end: 0.15rem;
		border-radius: 50%;
		vertical-align: 0.09em;
	}

	.compact .attempt-count {
		display: none;
	}

	@media (width >= 22rem) {
		.row-attempts {
			display: none;
		}
	}

	@media (width < 22rem) {
		.leaderboard-table .attempt-count {
			display: none;
		}
	}
</style>
