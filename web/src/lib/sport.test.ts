import { afterEach, expect, test, vi } from 'vitest';
import {
	activeSport,
	formatPace,
	loadSportFilters,
	saveSportFilters,
	rememberSport,
	rememberSportPage,
	redirectPath,
	restoreSport,
	scopeSportFetch,
	sportHref,
	sportOf,
	sportPageFetch,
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
	expect(sportHref('/activities?sport=run', 'ride')).toBe('/activities?sport=run');
	expect(sportHref('/activities?sport=ride', 'run')).toBe('/activities?sport=ride');
	expect(sportHref('/feed')).toBe('/feed?sport=run');
	for (const path of ['#today', '/auth/status', '//external.test/a', 'https://external.test/']) {
		expect(sportHref(path)).toBe(path);
	}
	expect(sportHref('/')).toBe('/?sport=run');
	expect(sportHref('/settings')).toBe('/settings?sport=run');
});

test('redirects to a member without dropping the requested sport, filters or fragment', () => {
	at('/');
	const requested = new URL('/u/nick?member=previous&sport=run#recent', origin);
	expect(redirectPath(requested, '/', { member: 'nick' })).toBe('/?member=nick&sport=run#recent');
	expect(redirectPath(requested, '/health', { member: null })).toBe('/health?sport=run#recent');
});

test('keeps Cycling on reload and back navigation even if the launch preference is Run', () => {
	at('/');
	rememberSport('run');
	for (const type of ['reload', 'back_forward']) {
		Object.assign(window, { performance: { getEntriesByType: () => [{ type }] } });
		restoreSport();
	}
	expect(history.replaceState).not.toHaveBeenCalled();
});

test('restores the initiating tab sport after a provider connection', () => {
	const url = at('/connections?connected=strava');
	rememberSportPage(new URL('/connections?sport=run', origin));
	vi.stubGlobal('localStorage', { getItem: () => 'ride' });
	restoreSport();
	expect(history.replaceState).toHaveBeenCalledWith(
		null,
		'',
		url.pathname + '?connected=strava&sport=run'
	);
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

test('preloads and redirects fetch for the destination sport before the address changes', async () => {
	at('/riders');
	const fetch = vi.fn<typeof globalThis.fetch>(async () => new Response('[]'));
	const scoped = scopeSportFetch(fetch, origin);
	const target = sportPageFetch(scoped, new URL('/gear?sport=run', origin));
	await target('/cairn.v1.GearService/ListGear');
	expect((fetch.mock.lastCall?.[1]?.headers as Headers).get('X-Peloton-Sport')).toBe('run');
	await target('/api/overview?sport=ride');
	expect((fetch.mock.lastCall?.[1]?.headers as Headers).has('X-Peloton-Sport')).toBe(false);
});

test('uses the next destination for the sport on a sign-in retry', () => {
	expect(
		sportOf(new URL('/login?error=invalid_credentials&next=%2Fstats%3Fsport%3Drun', origin))
	).toBe('run');
	expect(sportOf(new URL('/login?next=%2F%2Fother.test%2F%3Fsport%3Drun', origin))).toBe('ride');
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
