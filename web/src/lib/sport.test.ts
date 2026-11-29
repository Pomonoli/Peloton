import { afterEach, expect, test, vi } from 'vitest';
import {
	activeSport,
	formatPace,
	loadSportFilters,
	saveSportFilters,
	rememberSport,
	rememberSportPage,
	restoreSport,
	scopeSportFetch,
	sportHref,
	switchSportURL
} from './sport.js';

const origin = 'https://peloton.test';

function at(path: string) {
	const url = new URL(path, origin);
	vi.stubGlobal('window', { location: url });
	vi.stubGlobal('history', { replaceState: vi.fn(), state: null });
	const stored = new Map();
	const storage = {
		getItem: (key: string) => stored.get(key),
		setItem: (key: string, value: string) => stored.set(key, value)
	};
	vi.stubGlobal('localStorage', storage);
	vi.stubGlobal('sessionStorage', storage);
	return url;
}

afterEach(() => vi.unstubAllGlobals());

test('uses the initial URL and preserves filters and hashes when composing links', () => {
	at('/?sport=run');
	expect(activeSport()).toBe('run');
	expect(sportHref('/activities?sort=date#today')).toBe('/activities?sort=date&sport=run#today');
	expect(sportHref('/activities?sport=run', 'ride')).toBe('/activities');
	for (const path of ['#today', '/login', '//external.test/a', 'https://external.test/']) {
		expect(sportHref(path)).toBe(path);
	}
	expect(sportHref('/')).toBe('/?sport=run');
	expect(sportHref('/settings')).toBe('/settings?sport=run');
});

test('remembers separate destinations and restores the installed launch preference', () => {
	at('/');
	expect(activeSport()).toBe('ride');
	restoreSport();
	expect(history.replaceState).not.toHaveBeenCalled();
	rememberSport('run');
	restoreSport();
	expect(history.replaceState).toHaveBeenCalledWith(null, '', '/?sport=run');
	rememberSportPage(new URL('/settings', origin));
	rememberSportPage(new URL('/activities?sort=distance', origin));
	rememberSportPage(new URL('/stats?sport=run&year=2026', origin));
	expect(switchSportURL('run')).toBe('/stats?sport=run&year=2026');
	expect(switchSportURL('ride')).toBe('/activities?sort=distance');
});

test('retains explicit sport links even when storage is unavailable', () => {
	const url = at('/?sport=run');
	vi.stubGlobal('localStorage', null);
	vi.stubGlobal('sessionStorage', null);
	rememberSport('run');
	restoreSport();
	expect(history.replaceState).not.toHaveBeenCalled();
	rememberSportPage(url);
	expect(switchSportURL('run')).toBe('/?sport=run');
});

test('scopes only same-origin sport requests and preserves headers and overrides', async () => {
	at('/activities?sport=run');
	const fetch = vi.fn<typeof globalThis.fetch>(async () => new Response('[]'));
	const scoped = scopeSportFetch(fetch, origin);
	await scoped('/api/activities/feed', { headers: { Accept: 'application/json' } });
	expect((fetch.mock.lastCall?.[1]?.headers as Headers).get('X-Peloton-Sport')).toBe('run');
	expect((fetch.mock.lastCall?.[1]?.headers as Headers).get('Accept')).toBe('application/json');
	await scoped(
		new Request(origin + '/cairn.v1.GearService/ListGear', {
			headers: { Accept: 'application/proto' }
		})
	);
	expect((fetch.mock.lastCall?.[1]?.headers as Headers).get('Accept')).toBe('application/proto');
	await scoped(new URL(origin + '/api/overview?sport=ride'));
	expect((fetch.mock.lastCall?.[1]?.headers as Headers).has('X-Peloton-Sport')).toBe(false);
	await scoped('https://tile.test/api/a');
	expect(fetch.mock.lastCall?.[1]).toBeUndefined();
	await scoped('/auth/status');
	expect(fetch.mock.lastCall?.[1]).toBeUndefined();
});

test('formats pace in min/km and carries the seconds rollover', () => {
	expect(formatPace(1000 / 324)).toBe('5:24 /km');
	expect(formatPace(1000 / 299.9)).toBe('5:00 /km');
	for (const sample of [null, undefined, 0, -1, NaN, Infinity, Number.MIN_VALUE]) {
		expect(formatPace(sample)).toBe('—');
	}
});

test('keeps transient filters separate across sports and ignores unavailable storage', () => {
	const url = at('/activities?sport=run');
	expect(loadSportFilters('activities.alex')).toBeUndefined();
	saveSportFilters('activities.alex', { year: '2026' });
	url.searchParams.delete('sport');
	expect(loadSportFilters('activities.alex')).toBeUndefined();
	saveSportFilters('activities.alex', { year: '2025' });
	expect(loadSportFilters('activities.alex')).toEqual({ year: '2025' });
	url.searchParams.set('sport', 'run');
	expect(loadSportFilters('activities.alex')).toEqual({ year: '2026' });
	vi.stubGlobal('sessionStorage', null);
	saveSportFilters('activities.alex', {});
	expect(loadSportFilters('activities.alex')).toBeUndefined();
});
