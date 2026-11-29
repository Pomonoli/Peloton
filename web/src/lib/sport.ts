export type Sport = 'ride' | 'run';

const preference = 'peloton.sport';
const sharedPaths = /^\/(?:admin|connections|health|settings)(?:\/|$)/;
const appPaths =
	/^\/(?:activities|analysis|best-efforts|explore|gear|head-to-head|heatmap|records|review|riders|routes|segment|segments|shared|stats|u)(?:\/|$)/;

export function sportOf(url: { searchParams: Pick<URLSearchParams, 'get'> }): Sport {
	return url.searchParams.get('sport') === 'run' ? 'run' : 'ride';
}

export function activeSport(): Sport {
	return typeof window === 'undefined' ? 'ride' : sportOf(new URL(window.location.href));
}

export function sportHref(path: string, sport: Sport = activeSport()): string {
	if (!path.startsWith('/') || path.startsWith('//')) return path;
	const url = new URL(path, 'https://peloton.invalid');
	if (url.pathname !== '/' && !appPaths.test(url.pathname) && !sharedPaths.test(url.pathname))
		return path;
	if (sport === 'run') url.searchParams.set('sport', 'run');
	else if (url.searchParams.has('sport')) url.searchParams.delete('sport');
	else return path;
	return url.pathname + url.search + url.hash;
}

export function restoreSport() {
	const url = new URL(window.location.href);
	if (url.searchParams.has('sport')) {
		rememberSport(sportOf(url));
		return;
	}
	if (url.pathname !== '/') return;
	try {
		if (localStorage.getItem(preference) === 'run') {
			history.replaceState(
				history.state,
				'',
				sportHref(url.pathname + url.search + url.hash, 'run')
			);
		}
	} catch {
		// Storage can be disabled. Explicit sport links still work.
	}
}

export function rememberSport(sport: Sport) {
	try {
		localStorage.setItem(preference, sport);
	} catch {
		// Switching remains available without storage.
	}
}

export function rememberSportPage(url: URL) {
	if (url.pathname !== '/' && !appPaths.test(url.pathname)) return;
	try {
		sessionStorage.setItem(`${preference}.${sportOf(url)}`, url.pathname + url.search + url.hash);
	} catch {
		// Use the home page when the tab's session storage is unavailable.
	}
}

export function switchSportURL(sport: Sport): string {
	let path = '/';
	try {
		path = sessionStorage.getItem(`${preference}.${sport}`) || path;
	} catch {
		// Use the home page.
	}
	const url = sportHref(path, sport);
	return url.startsWith('/') && !url.startsWith('//') ? url : '/';
}

export function loadSportFilters<T>(key: string): T | undefined {
	try {
		const raw = sessionStorage.getItem(`${preference}.filter.${activeSport()}.${key}`);
		if (raw) return JSON.parse(raw) as T;
	} catch {
		// Storage can be blocked or cleared between visits.
	}
}

export function saveSportFilters(key: string, value: unknown): void {
	try {
		sessionStorage.setItem(`${preference}.filter.${activeSport()}.${key}`, JSON.stringify(value));
	} catch {
		// The current view remains usable without persistence.
	}
}

export function scopeSportFetch(base: typeof fetch, origin: string): typeof fetch {
	return (input, init) => {
		const href = typeof input === 'string' ? input : 'href' in input ? input.href : input.url;
		const url = new URL(href, origin);
		if (
			url.origin !== origin ||
			(!url.pathname.startsWith('/api/') && !url.pathname.startsWith('/cairn.v1.GearService/'))
		)
			return base(input, init);
		const headers = new Headers(
			init?.headers ?? (input instanceof Request ? input.headers : undefined)
		);
		if (!url.searchParams.has('sport')) headers.set('X-Peloton-Sport', activeSport());
		return base(input, { ...init, headers });
	};
}

export function formatPace(speedMps: number | null | undefined): string {
	if (speedMps == null || !Number.isFinite(speedMps) || speedMps <= 0) return '—';
	const seconds = Math.round(1000 / speedMps);
	if (!Number.isFinite(seconds)) return '—';
	return `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')} /km`;
}
