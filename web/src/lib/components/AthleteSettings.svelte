<script lang="ts">
	import { m } from '#lib/paraglide/messages.js';
	import { onMount } from 'svelte';
	import { formatDateOnly } from '#lib/format.js';

	type Spec = { key: string; label: string; unit: string; min: number; max: number };
	type Entry = { id: string; key: string; effective_date: string; value: number };

	let specs = $state<Spec[]>([]);
	let entries = $state<Entry[]>([]);
	let loading = $state(true);
	let loadFailed = $state(false);
	let error = $state<string | null>(null);
	let pending = $state(false);

	// per-metric "add entry" draft, keyed by metric key
	let draft = $state<Record<string, { date: string; value: number | undefined }>>({});
	let recalcBusy = $state(false);
	let recalcMsg = $state<string | null>(null);

	function today(): string {
		return new Date().toISOString().slice(0, 10);
	}

	// What each metric is and why we need it — shown under the metric heading so
	// athletes understand exactly how their input affects calculations.
	const WHY: Record<string, { what: string; used: string }> = {
		ftp_watts: {
			what: 'Functional Threshold Power — the highest power (watts) you can hold for ~1 hour.',
			used: 'The reference for power-based TSS on rides: Intensity = NormalizedPower ÷ FTP. It’s the single most important value for cycling load — get this right first.'
		},
		threshold_hr: {
			what: 'Lactate-threshold heart rate — the HR you can sustain at roughly a 1-hour all-out effort.',
			used: 'For rides without usable power, average heart rate relative to this threshold can estimate training stress.'
		},
		max_hr: {
			what: 'Highest observed heart rate.',
			used: 'Used as a fallback for heart-rate training zones when a threshold heart rate is unavailable.'
		},
		resting_hr: {
			what: 'Heart rate at complete rest (e.g. on waking).',
			used: 'With max HR it defines heart-rate reserve (Karvonen), a more personalised intensity scale, and is a simple recovery/fitness trend marker.'
		},
		weight_kg: {
			what: 'Body weight.',
			used: 'Weight helps estimate cycling power. Date each measurement so Peloton can use the right weight for past rides.'
		},
		height_cm: {
			what: 'Body height.',
			used: 'A dated measurement in your athlete profile.'
		},
		threshold_pace: {
			what: 'Threshold running pace — sustainable pace for ~1 hour (entered as seconds per km).',
			used: 'This measurement is stored in your athlete profile.'
		}
	};

	async function load() {
		loading = true;
		loadFailed = false;
		try {
			const res = await fetch('/api/athlete/metrics');
			if (!res.ok) throw new Error();
			const d = await res.json();
			specs = d.specs ?? [];
			entries = d.entries ?? [];
			for (const s of specs) if (!draft[s.key]) draft[s.key] = { date: today(), value: undefined };
		} catch {
			loadFailed = true;
		} finally {
			loading = false;
		}
	}

	onMount(load);

	const byKey = $derived.by(() => {
		const m: Record<string, Entry[]> = {};
		for (const e of entries) (m[e.key] ??= []).push(e);
		for (const list of Object.values(m))
			list.sort((a, b) => b.effective_date.localeCompare(a.effective_date));
		return m;
	});

	async function add(spec: Spec) {
		if (pending) return;
		error = null;
		const d = draft[spec.key];
		if (!d?.date || d.value == null) return;
		pending = true;
		try {
			const res = await fetch('/api/athlete/metrics', {
				method: 'PUT',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify({ key: spec.key, effective_date: d.date, value: d.value })
			});
			if (!res.ok) throw new Error();
			draft[spec.key] = { date: today(), value: undefined };
			await load();
		} catch {
			error = m.account_athlete_save_failed();
		} finally {
			pending = false;
		}
	}

	async function remove(id: string) {
		if (pending) return;
		error = null;
		pending = true;
		try {
			const res = await fetch(`/api/athlete/metrics/${id}`, { method: 'DELETE' });
			if (!res.ok) throw new Error();
			await load();
		} catch {
			error = m.account_athlete_remove_failed();
		} finally {
			pending = false;
		}
	}

	async function recalculate() {
		if (recalcBusy || pending) return;
		recalcBusy = true;
		recalcMsg = null;
		error = null;
		try {
			const res = await fetch('/api/athlete/recalculate', { method: 'POST' });
			if (!res.ok) throw new Error();
			const d = await res.json();
			recalcMsg = `Recalculated ${d.recomputed} activities · ${d.training_load_days} training-load days updated.`;
		} catch {
			error = m.account_athlete_recalculate_failed();
		} finally {
			recalcBusy = false;
		}
	}

	function fmtValue(spec: Spec, v: number): string {
		// Threshold pace is stored as sec/km — render as m:ss /km.
		if (spec.key === 'threshold_pace') {
			const m = Math.floor(v / 60);
			const s = Math.round(v % 60);
			return `${m}:${s.toString().padStart(2, '0')} /km`;
		}
		return `${v % 1 === 0 ? v : v.toFixed(1)} ${spec.unit}`;
	}
</script>

<div class="space-y-6">
	<header>
		<h1 class="page-title">{m.health_athlete_settings()}</h1>
		<p class="mt-1 max-w-2xl text-sm text-zinc-400">
			Dated physiological values, used to calculate Training Stress Score (TSS) and the fitness
			curves. Calculations interpolate between the nearest dates.
		</p>
	</header>
	<div class="flex flex-wrap items-center gap-3 surface p-4">
		<div class="text-sm text-zinc-300">
			Changed your values? Recompute TSS + the training-load history with the new numbers.
		</div>
		<button
			type="button"
			onclick={recalculate}
			disabled={recalcBusy || pending || loading || loadFailed}
			class="action action-primary"
		>
			{recalcBusy ? 'Recalculating…' : 'Recalculate training load'}
		</button>
		{#if recalcMsg}<span role="status" class="text-xs text-zinc-400">{recalcMsg}</span>{/if}
	</div>
	{#if error}
		<div
			role="alert"
			class="rounded border border-red-700/50 bg-red-950/30 px-3 py-2 text-xs text-red-300"
		>
			{error}
		</div>
	{/if}

	{#if loading}
		<p class="surface state-panel" role="status">{m.ride_loading()}</p>
	{:else if loadFailed}
		<div class="surface state-panel flex flex-wrap items-center justify-between gap-2">
			<p role="alert">{m.account_athlete_load_failed()}</p>
			<button type="button" class="action" onclick={load}>{m.community_retry()}</button>
		</div>
	{:else if specs.length === 0}
		<p class="surface state-panel">{m.account_athlete_empty()}</p>
	{:else}
		<div class="grid gap-4 lg:grid-cols-2">
			{#each specs as spec (spec.key)}
				{@const why = WHY[spec.key]}
				{@const dr = draft[spec.key]}
				<section class="surface p-3 sm:p-4">
					<div class="mb-1 flex items-baseline justify-between">
						<h2 class="section-title">{spec.label}</h2>
						<span class="text-xs text-zinc-500">{spec.unit}</span>
					</div>
					{#if why}
						<p class="mb-3 text-xs leading-relaxed text-zinc-500">
							<span class="text-zinc-400">{why.what}</span>
							{why.used}
						</p>
					{/if}

					{#if (byKey[spec.key] ?? []).length === 0}
						<p class="mb-3 text-xs text-quiet">No entries yet.</p>
					{:else}
						<ul class="mb-3 divide-y divide-zinc-800 rounded border border-zinc-800">
							{#each byKey[spec.key] ?? [] as e (e.id)}
								<li
									class="flex flex-wrap items-center justify-between gap-x-3 gap-y-1 px-2 py-1.5 text-sm sm:px-3"
								>
									<span class="text-zinc-400">{formatDateOnly(e.effective_date)}</span>
									<span class="flex items-center gap-3">
										<span class="metric-value font-medium text-zinc-100"
											>{fmtValue(spec, e.value)}</span
										>
										<button
											type="button"
											onclick={() => remove(e.id)}
											class="grid size-11 place-items-center rounded text-quiet hover:text-red-400"
											disabled={pending || recalcBusy}
											aria-label={m.account_athlete_delete_entry({
												metric: spec.label,
												date: formatDateOnly(e.effective_date)
											})}>✕</button
										>
									</span>
								</li>
							{/each}
						</ul>
					{/if}

					{#if dr}
						<form
							class="flex flex-wrap items-end gap-2"
							onsubmit={(event) => {
								event.preventDefault();
								void add(spec);
							}}
						>
							<div class="min-w-0">
								<label for={`d-${spec.key}`} class="mb-1 block text-xs text-quiet">Date</label>
								<input
									id={`d-${spec.key}`}
									type="date"
									required
									bind:value={dr.date}
									class="field"
								/>
							</div>
							<div class="min-w-0">
								<label for={`v-${spec.key}`} class="mb-1 block text-xs text-quiet">
									Value ({spec.unit})
								</label>
								<input
									id={`v-${spec.key}`}
									type="number"
									required
									step="any"
									min={spec.min}
									max={spec.max}
									placeholder={`${spec.min}–${spec.max}`}
									bind:value={dr.value}
									class="field w-24"
								/>
							</div>
							<button type="submit" disabled={pending || recalcBusy} class="action action-primary">
								Add
							</button>
						</form>
					{/if}
				</section>
			{/each}
		</div>
	{/if}
</div>
