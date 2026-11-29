<script module lang="ts">
	type Granularity = 'week' | 'month' | 'year';

	export type RunningPeriod = {
		period: Granularity;
		start: string;
		count: number;
		distance_m: number;
		average_pace_s_per_km: number | null;
	};
</script>

<script lang="ts">
	import { intlLocale, formatMetricDistance } from '#lib/format.js';
	import { m } from '#lib/paraglide/messages.js';
	import { formatPace } from '#lib/sport.js';

	let { periods }: { periods: RunningPeriod[] } = $props();
	let period = $state<Granularity>('month');
	const granularity = [
		{ value: 'week', label: m.sport_weekly },
		{ value: 'month', label: m.sport_monthly },
		{ value: 'year', label: m.sport_yearly }
	] as const;
	const visible = $derived(periods.filter((item) => item.period === period));
	const maxDistance = $derived(Math.max(1, ...visible.map((item) => item.distance_m)));
	const date = $derived(
		new Intl.DateTimeFormat(intlLocale(), {
			timeZone: 'UTC',
			year: 'numeric',
			month: period === 'year' ? undefined : 'short',
			day: period === 'week' ? 'numeric' : undefined
		})
	);
</script>

<section
	class="min-w-0 surface p-3 sm:p-4"
	aria-labelledby="running-trends"
	hidden={!periods.length}
>
	<div class="flex flex-wrap items-baseline justify-between gap-2">
		<h2 class="section-title" id="running-trends">{m.sport_running_trends()}</h2>
		<div class="flex flex-wrap gap-1" role="group" aria-label={m.sport_running_trends()}>
			{#each granularity as item (item.value)}
				<button
					type="button"
					class="tab-item min-h-11"
					aria-pressed={period === item.value}
					aria-current={period === item.value ? 'true' : undefined}
					onclick={() => (period = item.value)}>{item.label()}</button
				>
			{/each}
		</div>
	</div>
	<table class="mt-2 w-full text-sm">
		<thead class="text-xs text-quiet">
			<tr>
				<th class="p-1.5 text-left" scope="col">{m.detail_label_time()}</th>
				<th class="p-1.5 text-right" scope="col">{m.sport_runs()}</th>
				<th class="p-1.5 text-right" scope="col">{m.col_distance()}</th>
				<th class="p-1.5 text-right" scope="col">{m.sport_avg_pace()}</th>
			</tr>
		</thead>
		<tbody>
			{#each visible as item (item.start)}
				<tr class="border-t border-zinc-800">
					<th class="p-1.5 text-left font-normal" scope="row">
						{date.format(new Date(item.start + 'T00:00:00Z'))}
					</th>
					<td class="p-1.5 text-right">{item.count}</td>
					<td class="p-1.5 text-right">
						<span class="metric-value">{formatMetricDistance(item.distance_m, true)}</span>
						<div
							class="mt-1 ml-auto h-1 w-14 overflow-hidden rounded-full bg-zinc-800"
							aria-hidden="true"
						>
							<div
								class="h-full rounded-full bg-accent-500"
								style:width={`${(100 * item.distance_m) / maxDistance}%`}
							></div>
						</div>
					</td>
					<td class="metric-value p-1.5 text-right">
						{formatPace(
							item.average_pace_s_per_km == null ? null : 1000 / item.average_pace_s_per_km
						)}
					</td>
				</tr>
			{/each}
		</tbody>
	</table>
</section>
