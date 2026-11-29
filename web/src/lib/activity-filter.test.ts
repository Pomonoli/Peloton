import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ActivityFilter, humanize, rangeSpecs, RANGE_KEYS, SORTS } from './activity-filter.svelte';
import { setPrefs } from './prefs.svelte';

process.env.TZ = 'UTC';

beforeEach(() => setPrefs({ units: 'metric', running: false }));

describe('humanize', () => {
	it('title-cases words', () => {
		expect(humanize('ride_road')).toBe('Ride Road');
	});
});

describe('rangeSpecs', () => {
	it('covers every range key', () => {
		expect(rangeSpecs('metric').map((r) => r.key)).toEqual([...RANGE_KEYS]);
	});

	it('converts display units to SI', () => {
		const si = (units: 'metric' | 'imperial', key: string, v: number) =>
			rangeSpecs(units)
				.find((r) => r.key === key)
				?.toSI(v);
		expect(si('metric', 'distance', 5)).toBe(5000);
		expect(si('imperial', 'distance', 1)).toBeCloseTo(1609.344);
		expect(si('metric', 'duration', 1.5)).toBe(5400);
		expect(si('metric', 'elevation', 10)).toBe(10);
		expect(si('imperial', 'elevation', 3.28084)).toBeCloseTo(1);
		expect(si('metric', 'speed', 36)).toBe(10);
		expect(si('imperial', 'speed', 3600)).toBeCloseTo(1609.344);
		expect(si('metric', 'hr', 150)).toBe(150);
		expect(si('metric', 'power', 250)).toBe(250);
	});

	it('labels units per system', () => {
		const units = (u: 'metric' | 'imperial') => rangeSpecs(u).map((r) => r.unit);
		expect(units('metric')).toEqual(['km', 'h', 'm', 'km/h', 'bpm', 'W']);
		expect(units('imperial')).toEqual(['mi', 'h', 'ft', 'mph', 'bpm', 'W']);
	});
});

describe('ActivityFilter', () => {
	it('defaults to an inactive filter', () => {
		const f = new ActivityFilter();
		expect(f.active).toBe(false);
		expect(f.params().toString()).toBe('sort=date_desc');
	});

	it('seeds from URL params and ignores unknown sorts', () => {
		const f = new ActivityFilter(
			new URLSearchParams(
				'type=run&discipline=run_trail&from=2024-01-01&to=2024-02-01&sort=speed_desc'
			)
		);
		expect(f).toMatchObject({
			type: 'run',
			discipline: 'run_trail',
			from: '2024-01-01',
			to: '2024-02-01',
			sort: 'speed_desc'
		});
		expect(f.active).toBe(true);
		expect(new ActivityFilter(new URLSearchParams('sort=bogus')).sort).toBe(SORTS[0]?.value);
	});

	it('setType toggles and clears the discipline', () => {
		const f = new ActivityFilter();
		f.discipline = 'ride_mtb';
		f.setType('ride');
		expect([f.type, f.discipline]).toEqual(['ride', '']);
		f.setType('ride');
		expect(f.type).toBe('');
	});

	describe('applyPreset', () => {
		beforeEach(() => {
			vi.useFakeTimers();
			vi.setSystemTime(new Date('2024-03-10T12:00:00Z'));
		});
		afterEach(() => vi.useRealTimers());

		it('sets from to today minus N days and toggles off', () => {
			const f = new ActivityFilter();
			f.year = '2023';
			f.applyPreset(7);
			expect([f.preset, f.from, f.to, f.year]).toEqual([7, '2024-03-03', '', '']);
			f.applyPreset(7);
			expect([f.preset, f.from, f.to]).toEqual([null, '', '']);
		});
	});

	it('applyYear spans a half-open year and clears when empty', () => {
		const f = new ActivityFilter();
		f.preset = 30;
		f.year = '2023';
		f.applyYear();
		expect([f.preset, f.from, f.to]).toEqual([null, '2023-01-01', '2024-01-01']);
		f.year = '';
		f.applyYear();
		expect([f.from, f.to]).toEqual(['', '']);
	});

	it('dateEdited drops preset and year', () => {
		const f = new ActivityFilter();
		f.preset = 7;
		f.year = '2023';
		f.dateEdited();
		expect([f.preset, f.year]).toEqual([null, '']);
	});

	it('builds query params in SI units', () => {
		const f = new ActivityFilter();
		f.type = 'ride';
		f.discipline = 'ride_road';
		f.from = '2024-01-01';
		f.to = '2024-02-01';
		const spec = (key: string) => f.rangeSpecs.find((r) => r.key === key)!;
		f.setRangeValue(spec('distance'), 'min', 10);
		f.setRangeValue(spec('speed'), 'min', NaN);
		f.setRangeValue(spec('speed'), 'max', 36);
		f.setRangeValue(spec('hr'), 'min', -5);
		f.setRangeValue(spec('hr'), 'max', 0);
		expect(f.rangesActive).toBe(true);
		expect(Object.fromEntries(f.params())).toEqual({
			sort: 'date_desc',
			type: 'ride',
			discipline: 'ride_road',
			from: '2024-01-01',
			to: '2024-02-01',
			distance_min_m: '10000',
			speed_max_mps: '10',
			hr_max_bpm: '0'
		});
	});

	it('uses imperial specs when prefs say so', () => {
		setPrefs({ units: 'imperial' });
		const f = new ActivityFilter();
		f.setRangeValue(
			f.rangeSpecs.find((r) => r.key === 'elevation')!,
			'max',
			3280.84
		);
		expect(Number(f.params().get('elevation_max_m'))).toBeCloseTo(1000);
	});

	it('change keys track their inputs', () => {
		const f = new ActivityFilter();
		const imm = f.immediateKey;
		const txt = f.textKey;
		f.from = '2024-01-01';
		expect(f.immediateKey).toBe(imm);
		expect(f.textKey).not.toBe(txt);
		f.sort = 'date_asc';
		expect(f.immediateKey).not.toBe(imm);
	});

	it('clear resets everything but the sort', () => {
		const f = new ActivityFilter(new URLSearchParams('type=run&sort=date_asc'));
		f.year = '2024';
		f.preset = 7;
		f.setRangeValue(
			f.rangeSpecs.find((r) => r.key === 'power')!,
			'min',
			100
		);
		f.clear();
		expect(f.active).toBe(false);
		expect([f.year, f.preset, f.sort]).toEqual(['', null, 'date_asc']);
	});
});

describe('filter boundaries', () => {
	it('removes cleared bounds while keeping explicit zero', () => {
		const filter = new ActivityFilter();
		const distance = filter.rangeSpecs.find((range) => range.key === 'distance')!;
		filter.setRangeValue(distance, 'min', 3);
		filter.setRangeValue(distance, 'max', 20);
		filter.setRangeValue(distance, 'min', undefined);
		expect(filter.params().has('distance_min_m')).toBe(false);
		expect(filter.params().get('distance_max_m')).toBe('20000');
		filter.setRangeValue(distance, 'max', 0);
		expect(filter.params().get('distance_max_m')).toBe('0');
		filter.setRangeValue(distance, 'max', undefined);
		expect(filter.rangesActive).toBe(false);
		expect(filter.params().has('distance_max_m')).toBe(false);
	});

	it.each([
		['metric', 'imperial', 50, 50000, 31.0685596],
		['imperial', 'metric', 50, 80467.2, 80.4672]
	] as const)(
		'maintains physical bounds when going from %s to %s',
		(start, next, entry, metres, display) => {
			setPrefs({ units: start });
			const filter = new ActivityFilter();
			filter.setRangeValue(filter.rangeSpecs[0]!, 'min', entry);
			const saved = JSON.stringify(filter.rangesSI);
			setPrefs({ units: next });
			const restored = new ActivityFilter();
			restored.rangesSI = JSON.parse(saved);
			restored.sort = 'distance_desc';
			expect(restored.rangeValue(restored.rangeSpecs[0]!, 'min')).toBeCloseTo(display);
			expect(Number(restored.params().get('distance_min_m'))).toBeCloseTo(metres);
		}
	);

	it('seeds an SI drill-down and reverses minimum and maximum pace bounds', () => {
		const filter = new ActivityFilter(new URLSearchParams('distance_min_m=5000'), 'run');
		const pace = filter.rangeSpecs.find((range) => range.key === 'speed')!;
		filter.setRangeValue(pace, 'min', 4);
		filter.setRangeValue(pace, 'max', 6);
		expect(filter.params().get('distance_min_m')).toBe('5000');
		expect(Number(filter.params().get('speed_max_mps'))).toBeCloseTo(1000 / 240);
		expect(Number(filter.params().get('speed_min_mps'))).toBeCloseTo(1000 / 360);
		expect(filter.rangeValue(pace, 'max')).toBeCloseTo(6);
	});

	it.each([
		['2026-01-01', '2026-01-01', '2026-01-02'],
		['2026-01-30', '2026-01-31', '2026-02-01'],
		['2026-12-31', '2026-12-31', '2027-01-01'],
		['2028-02-28', '2028-02-29', '2028-03-01']
	])('queries the UTC days %s through %s with an exclusive API bound', (from, through, to) => {
		const filter = new ActivityFilter();
		filter.fromDay = from;
		filter.throughDay = through;
		const query = filter.params();
		expect(query.get('from')).toBe(from);
		expect(query.get('to')).toBe(to);
		const drillDown = new ActivityFilter(query);
		expect(drillDown.throughDay).toBe(through);
		expect(drillDown.params().get('to')).toBe(to);
		filter.throughDay = '';
		expect(filter.params().has('to')).toBe(false);
	});

	it('passes through explicit timestamp boundaries from existing links', () => {
		const filter = new ActivityFilter(
			new URLSearchParams({
				from: '2026-12-30T23:00:00Z',
				to: '2026-12-31T18:00:00Z'
			})
		);
		expect(filter.fromDay).toBe('2026-12-30');
		expect(filter.throughDay).toBe('2026-12-31');
		expect(filter.params().get('to')).toBe('2026-12-31T18:00:00Z');
	});
});
