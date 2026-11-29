<script lang="ts">
	import { activeSport, sportHref } from '#lib/sport.js';
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { ACTIVITY_TYPES, DISCIPLINES, typeLabel } from '#lib/activity-types.js';
	import { loadActivityGear, supportsActivityType, type GearView } from '#lib/gear.js';
	import SportIcon from '#lib/components/SportIcon.svelte';
	import GearPicker from '#lib/components/GearPicker.svelte';
	import { m } from '#lib/paraglide/messages.js';

	// Manual activity entry — posts to the REST endpoint, which feeds the same
	// ingest → merge pipeline as imports (provider = "manual").

	let type = $state<string>(activeSport());
	let discipline = $state('');
	let title = $state('');
	let description = $state('');
	let startDate = $state('');
	let startClock = $state('');
	let durationMin = $state<number | ''>('');
	let movingMin = $state<number | ''>('');
	let distanceKm = $state<number | ''>('');
	let elevationGainM = $state<number | ''>('');

	let customSubtype = $state('');
	// Gear: blank keeps the sport's default (applied by the server); a pick is
	// the user's choice.
	let gearId = $state('');
	let gear = $state<GearView[]>([]);
	onMount(async () => {
		gear = await loadActivityGear(fetch, window.location.origin);
	});

	let saving = $state(false);
	let errMsg = $state<string | null>(null);

	const disciplineOptions = $derived(DISCIPLINES[type] ?? []);
	function onTypeChange() {
		if (discipline && !disciplineOptions.includes(discipline)) discipline = '';
		const selected = gear.find((item) => item.id === gearId);
		if (selected && !supportsActivityType(selected.kind, type)) gearId = '';
	}

	const browserTz = Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';

	async function create() {
		if (saving) return;
		errMsg = null;
		const start = new Date(`${startDate}T${startClock}`);
		if (!Number.isFinite(start.getTime())) {
			errMsg = m.manual_start_required();
			return;
		}
		if (!durationMin || durationMin <= 0) {
			errMsg = 'Enter a duration in minutes.';
			return;
		}
		saving = true;
		const body = {
			type,
			discipline,
			title: title.trim(),
			description: description.trim(),
			start_time: start.toISOString(),
			timezone: browserTz,
			elapsed_duration_s: Number(durationMin) * 60,
			moving_duration_s: movingMin ? Number(movingMin) * 60 : 0,
			distance_m: typeof distanceKm === 'number' ? Math.round(distanceKm * 1000) : null,
			elevation_gain_m: typeof elevationGainM === 'number' ? elevationGainM : null,

			custom_subtype: customSubtype.trim(),
			gear_id: gearId
		};
		try {
			const res = await fetch('/api/activities/manual', {
				method: 'POST',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify(body)
			});
			if (!res.ok) throw new Error((await res.text()).trim() || `HTTP ${res.status}`);
			const out = await res.json();
			goto(sportHref(`/activities/${out.activity_id}`));
		} catch (e) {
			errMsg = (e as Error).message;
			saving = false;
		}
	}
</script>

<div class="mx-auto max-w-2xl px-4 py-6">
	<a href={sportHref('/activities')} class="text-sm text-zinc-400 hover:text-zinc-200"
		>← Activities</a
	>
	<h1 class="mt-2 flex items-center gap-2 page-title">
		<SportIcon {type} size={24} /> New activity
	</h1>
	<p class="mt-1 text-sm text-zinc-500">
		Log an activity by hand — no file or device needed. It becomes a normal activity you can edit,
		share, and add data to later.
	</p>

	<form
		class="mt-6 space-y-5"
		onsubmit={(e) => {
			e.preventDefault();
			create();
		}}
	>
		<div class="grid grid-cols-2 gap-4 max-md:grid-cols-1">
			<div>
				<label class="block text-xs uppercase tracking-wide text-zinc-500" for="type">Sport</label>
				<select
					id="type"
					bind:value={type}
					onchange={onTypeChange}
					class="mt-1 w-full rounded border border-zinc-800 bg-panel px-3 py-2 text-sm capitalize"
				>
					{#each ACTIVITY_TYPES as t (t)}
						<option value={t}>{typeLabel(t)}</option>
					{/each}
				</select>
			</div>
			<div>
				<label class="block text-xs uppercase tracking-wide text-zinc-500" for="disc"
					>Discipline</label
				>
				<select
					id="disc"
					bind:value={discipline}
					disabled={disciplineOptions.length === 0}
					class="mt-1 w-full rounded border border-zinc-800 bg-panel px-3 py-2 text-sm capitalize disabled:opacity-50"
				>
					<option value="">— none —</option>
					{#each disciplineOptions as d (d)}
						<option value={d}>{typeLabel(d)}</option>
					{/each}
				</select>
			</div>
		</div>

		{#if gear.length > 0}
			<div>
				<label class="block text-xs uppercase tracking-wide text-zinc-500" for="gear"
					>{m.gear_title()}</label
				>
				<GearPicker {gear} {type} bind:value={gearId} />
			</div>
		{/if}

		<div>
			<label class="block text-xs uppercase tracking-wide text-zinc-500" for="title">Title</label>
			<input
				id="title"
				bind:value={title}
				class="mt-1 w-full rounded border border-zinc-800 bg-panel px-3 py-2 text-sm"
			/>
		</div>

		<div>
			<label class="block text-xs uppercase tracking-wide text-zinc-500" for="desc"
				>Description</label
			>
			<textarea
				id="desc"
				bind:value={description}
				rows="2"
				class="mt-1 w-full rounded border border-zinc-800 bg-panel px-3 py-2 text-sm"></textarea>
		</div>

		<div class="grid grid-cols-2 gap-4 max-md:grid-cols-1">
			<fieldset>
				<legend class="block text-xs uppercase tracking-wide text-zinc-500">
					{m.manual_start_zone({ zone: browserTz })}
				</legend>
				<div class="grid grid-cols-[minmax(0,1fr)_5.5rem] gap-2">
					<label class="sr-only" for="start-date">{m.manual_start_date()}</label>
					<input
						id="start-date"
						type="date"
						bind:value={startDate}
						required
						class="mt-1 w-full rounded border border-zinc-800 bg-panel px-3 py-2 text-sm"
					/>
					<label class="sr-only" for="start-clock">{m.manual_start_clock()}</label>
					<input
						id="start-clock"
						type="text"
						bind:value={startClock}
						pattern="(?:[01][0-9]|2[0-3]):[0-5][0-9]"
						placeholder="HH:mm"
						maxlength="5"
						required
						class="mt-1 w-full rounded border border-zinc-800 bg-panel px-2 py-2 text-sm tabular-nums"
					/>
				</div>
			</fieldset>
			<div class="grid grid-cols-2 gap-2">
				<div>
					<label class="block text-xs uppercase tracking-wide text-zinc-500" for="dur"
						>Duration (min)</label
					>
					<input
						id="dur"
						type="number"
						min="1"
						bind:value={durationMin}
						class="mt-1 w-full rounded border border-zinc-800 bg-panel px-3 py-2 text-sm"
					/>
				</div>
				<div>
					<label class="block text-xs uppercase tracking-wide text-zinc-500" for="mov"
						>Moving (min)</label
					>
					<input
						id="mov"
						type="number"
						min="0"
						bind:value={movingMin}
						placeholder="opt"
						class="mt-1 w-full rounded border border-zinc-800 bg-panel px-3 py-2 text-sm"
					/>
				</div>
			</div>
		</div>

		<div class="grid grid-cols-2 gap-4 max-md:grid-cols-1">
			<div>
				<label class="block text-xs uppercase tracking-wide text-zinc-500" for="dist"
					>Distance (km)</label
				>
				<input
					id="dist"
					type="number"
					min="0"
					step="0.01"
					bind:value={distanceKm}
					class="mt-1 w-full rounded border border-zinc-800 bg-panel px-3 py-2 text-sm"
				/>
			</div>
			<div>
				<label class="block text-xs uppercase tracking-wide text-zinc-500" for="elev"
					>Elevation gain (m)</label
				>
				<input
					id="elev"
					type="number"
					min="0"
					bind:value={elevationGainM}
					class="mt-1 w-full rounded border border-zinc-800 bg-panel px-3 py-2 text-sm"
				/>
			</div>
		</div>

		<div>
			<label class="block text-xs uppercase tracking-wide text-zinc-500" for="subtype"
				>Custom subtype</label
			>
			<input
				id="subtype"
				bind:value={customSubtype}
				placeholder="e.g. Strength, Yoga"
				class="mt-1 w-full rounded border border-zinc-800 bg-panel px-3 py-2 text-sm"
			/>
		</div>

		<fieldset class="flex flex-wrap gap-4"></fieldset>

		{#if errMsg}
			<div class="rounded border border-red-700/50 bg-red-950/30 px-3 py-2 text-xs text-red-300">
				{errMsg}
			</div>
		{/if}

		<div class="flex gap-2">
			<button
				type="submit"
				disabled={saving}
				class="rounded bg-accent-600 px-4 py-2 text-sm font-medium text-on-accent hover:bg-accent-500 disabled:opacity-50"
			>
				{saving ? 'Creating…' : 'Create activity'}
			</button>
			<a
				href={sportHref('/activities')}
				class="rounded border border-zinc-700 px-4 py-2 text-sm hover:bg-zinc-800">Cancel</a
			>
		</div>
	</form>
</div>
