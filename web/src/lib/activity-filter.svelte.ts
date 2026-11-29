import type { ReadonlyURLSearchParams } from '$app/state';
import { prefs, type Units } from '#lib/prefs.svelte.js';
import { m } from '#lib/paraglide/messages.js';
import type { Sport } from '#lib/sport.js';

// The standard activity filter: one reactive model shared by every view that
// takes the server's activity filter params (/activities feed, /heatmap).
// ActivityFilterBar renders it; pages call params() to build the query.

export type Facet = { value: string; count: number };
export type ActivityFacets = { types: Facet[]; disciplines: Facet[]; years?: Facet[] };

export const SORTS = [
	{ value: 'date_desc', label: 'Newest first' },
	{ value: 'date_asc', label: 'Oldest first' },
	{ value: 'distance_desc', label: 'Longest distance' },
	{ value: 'duration_desc', label: 'Longest duration' },
	{ value: 'elevation_desc', label: 'Most climbing' },
	{ value: 'speed_desc', label: 'Fastest average' }
];

// Quick date presets — "last N days" sets from = today-N, to = open.
export function activitySortLabel(value: (typeof SORTS)[number], sport: Sport) {
	return sport === 'run' && value.value === 'speed_desc'
		? m.activity_filter_fastest_pace()
		: value.label;
}

export const DATE_PRESETS = [
	{ label: '7d', days: 7 },
	{ label: '30d', days: 30 },
	{ label: '90d', days: 90 },
	{ label: '1y', days: 365 }
];

export const RANGE_KEYS = ['distance', 'duration', 'elevation', 'speed', 'hr', 'power'] as const;
export type RangeKey = (typeof RANGE_KEYS)[number];
type Bound = 'min' | 'max';
const bounds = ['min', 'max'] as const;
type RangeBounds = Record<Bound, number | undefined>;
export type RangeSpec = {
	key: RangeKey;
	label: string;
	unit: string;
	toSI: (v: number) => number;
	fromSI: (v: number) => number;
	reverse?: boolean;
	param: string; // '{}' is replaced with min/max
};

// Numeric ranges are entered in the user's display units (same constants as
// #lib/format) and converted to the SI query params the API expects.
const M_PER_MILE = 1609.344;
const FT_PER_M = 3.28084;
export function rangeSpecs(units: Units, sport: Sport = 'ride'): RangeSpec[] {
	const imperial = units === 'imperial';
	const distanceFactor = imperial ? M_PER_MILE : 1000;
	const speedFactor = (imperial ? M_PER_MILE : 1000) / 3600;
	return [
		{
			key: 'distance',
			label: 'Distance',
			unit: imperial ? 'mi' : 'km',
			toSI: (v) => v * distanceFactor,
			fromSI: (v) => v / distanceFactor,
			param: 'distance_{}_m'
		},
		{
			key: 'duration',
			label: 'Duration',
			unit: 'h',
			toSI: (v) => v * 3600,
			fromSI: (v) => v / 3600,
			param: 'duration_{}_s'
		},
		{
			key: 'elevation',
			label: 'Elevation gain',
			unit: imperial ? 'ft' : 'm',
			toSI: (v) => (imperial ? v / FT_PER_M : v),
			fromSI: (v) => (imperial ? v * FT_PER_M : v),
			param: 'elevation_{}_m'
		},
		sport === 'run'
			? {
					key: 'speed',
					label: m.sport_avg_pace(),
					unit: 'min/km',
					toSI: (v) => 1000 / 60 / v,
					fromSI: (v) => 1000 / 60 / v,
					reverse: true,
					param: 'speed_{}_mps'
				}
			: {
					key: 'speed',
					label: 'Avg speed',
					unit: imperial ? 'mph' : 'km/h',
					toSI: (v) => v * speedFactor,
					fromSI: (v) => v / speedFactor,
					param: 'speed_{}_mps'
				},
		{
			key: 'hr',
			label: 'Avg heart rate',
			unit: 'bpm',
			toSI: (v) => v,
			fromSI: (v) => v,
			param: 'hr_{}_bpm'
		},
		{
			key: 'power',
			label: 'Avg power',
			unit: 'W',
			toSI: (v) => v,
			fromSI: (v) => v,
			param: 'power_{}_w'
		}
	];
}

function emptyRanges(): Record<RangeKey, RangeBounds> {
	return Object.fromEntries(
		RANGE_KEYS.map((k) => [k, { min: undefined, max: undefined }])
	) as Record<RangeKey, RangeBounds>;
}
export function humanize(v: string): string {
	return v.replace(/_/g, ' ').replace(/\b\w/g, (c) => c.toUpperCase());
}

const DAY_MS = 86400000;

function filterDate(value: string, deltaMs = 0): string {
	const time = Date.parse(value);
	return Number.isFinite(time) ? new Date(time + deltaMs).toISOString().slice(0, 10) : '';
}

function rangeParam(spec: RangeSpec, bound: Bound): string {
	return spec.param.replace('{}', bound);
}

function numericBound(value: string | number | undefined | null): number | undefined {
	if (value == null || (typeof value === 'string' && value.trim() === '')) return;
	const number = Number(value);
	if (Number.isFinite(number) && number >= 0) return number;
}

function displayBound(spec: RangeSpec, bound: Bound): Bound {
	return spec.reverse ? (bound === 'min' ? 'max' : 'min') : bound;
}

export class ActivityFilter {
	type = $state('');
	discipline = $state('');
	sort = $state('date_desc');
	// Half-open date range: from inclusive, to exclusive. Seeded from the URL
	// so dashboard blocks can deep-link a pre-filtered view.
	from = $state('');
	to = $state('');
	preset = $state<number | null>(null);
	// Year is sugar over from/to; options come from the (unfiltered) years facet.
	year = $state('');
	rangesSI = $state<Record<RangeKey, RangeBounds>>(emptyRanges());
	moreFilters = $state(false);
	// Gear id ('' = any), deep-linkable from the gear page.
	gearId = $state('');

	constructor(params?: ReadonlyURLSearchParams, sport: Sport = 'ride') {
		this.sport = sport;
		if (!params) return;
		this.type = params.get('type') ?? '';
		this.discipline = params.get('discipline') ?? '';
		this.from = params.get('from') ?? '';
		this.to = params.get('to') ?? '';
		this.gearId = params.get('gear_id') ?? '';
		for (const spec of rangeSpecs('metric', sport)) {
			for (const bound of bounds) {
				this.rangesSI[spec.key][bound] = numericBound(params.get(rangeParam(spec, bound)));
			}
		}
		this.moreFilters = this.rangesActive;
		const sort = params.get('sort') ?? '';
		if (SORTS.some((s) => s.value === sort)) this.sort = sort;
	}

	private readonly sport: Sport;
	get rangeSpecs() {
		return rangeSpecs(prefs.units, this.sport);
	}
	readonly rangesActive = $derived(
		Object.values(this.rangesSI).some((r) => r.min !== undefined || r.max !== undefined)
	);
	readonly active = $derived(
		this.type !== '' ||
			this.discipline !== '' ||
			this.from !== '' ||
			this.to !== '' ||
			this.gearId !== '' ||
			this.rangesActive
	);

	// Change keys for pages to react to: chip/select edits should re-query at
	// once, free-text (dates, ranges) after a debounce.
	readonly immediateKey = $derived(
		JSON.stringify([this.type, this.discipline, this.sort, this.gearId])
	);
	readonly textKey = $derived(JSON.stringify([this.from, this.to, this.rangesSI]));

	get fromDay(): string {
		return filterDate(this.from);
	}
	set fromDay(day: string) {
		this.from = day;
	}

	// Display the last included UTC day. URLs and persisted dates continue to
	// carry API boundaries, including RFC3339 cutoffs from existing links.
	get throughDay(): string {
		return filterDate(this.to, -1);
	}
	set throughDay(day: string) {
		this.to = filterDate(day, DAY_MS);
	}

	rangeValue(spec: RangeSpec, bound: Bound): number | undefined {
		const value = this.rangesSI[spec.key][displayBound(spec, bound)];
		return value === undefined ? undefined : numericBound(spec.fromSI(value));
	}

	setRangeValue(spec: RangeSpec, bound: Bound, value: number | undefined) {
		const number = numericBound(value);
		this.rangesSI[spec.key][displayBound(spec, bound)] =
			number === undefined ? undefined : numericBound(spec.toSI(number));
	}

	setType(v: string) {
		this.type = this.type === v ? '' : v;
		this.discipline = '';
	}

	applyPreset(days: number) {
		this.year = '';
		if (this.preset === days) {
			this.preset = null;
			this.from = '';
			this.to = '';
			return;
		}
		this.preset = days;
		// eslint-disable-next-line svelte/prefer-svelte-reactivity -- local scratch date
		const d = new Date();
		d.setUTCDate(d.getUTCDate() - days);
		this.from = d.toISOString().slice(0, 10);
		this.to = '';
	}

	applyYear() {
		this.preset = null;
		if (this.year) {
			this.from = `${this.year}-01-01`;
			this.to = `${Number(this.year) + 1}-01-01`;
		} else {
			this.from = '';
			this.to = '';
		}
	}

	// Manual date edits drop the preset/year shortcuts that no longer apply.
	dateEdited() {
		this.preset = null;
		this.year = '';
	}

	clear() {
		this.type = '';
		this.discipline = '';
		this.from = '';
		this.to = '';
		this.preset = null;
		this.year = '';
		this.rangesSI = emptyRanges();
		this.gearId = '';
	}

	// Query params in the server's shared filter vocabulary (activities_feed.go).
	params(): URLSearchParams {
		// eslint-disable-next-line svelte/prefer-svelte-reactivity -- built and returned, never observed
		const q = new URLSearchParams({ sort: this.sort });
		if (this.type) q.set('type', this.type);
		if (this.discipline) q.set('discipline', this.discipline);
		if (this.from) q.set('from', this.from);
		if (this.to) q.set('to', this.to);
		if (this.gearId) q.set('gear_id', this.gearId);
		for (const spec of this.rangeSpecs) {
			for (const bound of bounds) {
				const value = this.rangesSI[spec.key][bound];
				if (value !== undefined) q.set(rangeParam(spec, bound), String(value));
			}
		}
		return q;
	}
}
