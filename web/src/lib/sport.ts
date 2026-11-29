export type Sport = 'ride' | 'run';

const preference = 'peloton.sport';
const sharedPaths = /^\/(?:admin|connections|health|settings)(?:\/|$)/;
const authPaths = /^\/(?:forgot-password|login|reset-password|signup)$/;
const appPaths =
	/^\/(?:a|activities|analysis|athlete|best-efforts|clubs|explore|feed|friends|gear|head-to-head|heatmap|notifications|records|review|riders|routes|segment|segments|shared|stats|u)(?:\/|$)/;

type SportURL = { pathname?: string; searchParams: Pick<URLSearchParams, 'get'> };

export function explicitSport(url: SportURL): Sport | undefined {
	let value = url.searchParams.get('sport');
	// Password and identity-provider retries may carry only the original next URL.
	const next =
		url.pathname === '/login' && (url.searchParams.get('next') ?? url.searchParams.get('redirect'));
	if (value === null && next && URL.canParse(next, 'https://peloton.invalid')) {
		const destination = new URL(next, 'https://peloton.invalid');
		if (destination.origin === 'https://peloton.invalid')
			value = destination.searchParams.get('sport');
	}
	if (value === 'ride' || value === 'run') return value;
}

export function sportOf(url: SportURL): Sport {
	return explicitSport(url) ?? 'ride';
}

export function activeSport(): Sport {
	return typeof window === 'undefined' ? 'ride' : sportOf(new URL(window.location.href));
}

export function sportHref(path: string, sport: Sport = activeSport()): string {
	if (!path.startsWith('/') || path.startsWith('//')) return path;
	const url = new URL(path, 'https://peloton.invalid');
	if (!isSportPage(url.pathname) || explicitSport(url) || sport === 'ride') return path;
	url.searchParams.set('sport', sport);
	return localPath(url);
}

export function localPath(url: Pick<URL, 'pathname' | 'search' | 'hash'>): string {
	return url.pathname + url.search + url.hash;
}

function isSportPage(pathname: string) {
	return (
		pathname === '/' ||
		appPaths.test(pathname) ||
		sharedPaths.test(pathname) ||
		authPaths.test(pathname)
	);
}

// Preserve the requested sport and filters when a legacy or guarded page redirects.
export function redirectPath(
	request: URL,
	pathname: string,
	params: Record<string, string | null> = {}
): string {
	const url = new URL(request.href);
	url.pathname = pathname;
	for (const [key, value] of Object.entries(params)) {
		if (value === null) url.searchParams.delete(key);
		else url.searchParams.set(key, value);
	}
	return localPath(url);
}

export function restoreSport() {
	const url = new URL(window.location.href);
	if (explicitSport(url)) return;
	// A legacy Cycling history entry or reload already has its context. Apply
	// the launch preference only to a fresh navigation to the app's start URL.
	const navigation = window.performance?.getEntriesByType('navigation')[0] as
		PerformanceNavigationTiming | undefined;
	const freshLaunch = url.pathname === '/' && (!navigation || navigation.type === 'navigate');
	const accountReturn =
		url.pathname === '/login' ||
		(url.pathname === '/connections' &&
			(url.searchParams.has('connected') || url.searchParams.has('error')));
	try {
		const stored = accountReturn
			? sessionStorage.getItem(preference)
			: freshLaunch
				? localStorage.getItem(preference)
				: null;
		if (stored === 'run') history.replaceState(history.state, '', sportHref(localPath(url), 'run'));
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
	if (!isSportPage(url.pathname) || authPaths.test(url.pathname)) return;
	const sport = sportOf(url);
	rememberSport(sport);
	try {
		sessionStorage.setItem(preference, sport);
		if (url.pathname === '/' || appPaths.test(url.pathname)) {
			sessionStorage.setItem(`${preference}.${sport}`, localPath(url));
		}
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

export function scopeSportFetch(
	base: typeof fetch,
	origin: string,
	targetSport?: Sport
): typeof fetch {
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
		if (!url.searchParams.has('sport') && (targetSport || !headers.has('X-Peloton-Sport'))) {
			headers.set('X-Peloton-Sport', targetSport ?? activeSport());
		}
		return base(input, { ...init, headers });
	};
}

// Load can run before the browser commits the destination, for example when
// preloading a link or following a redirect. Scope to the load event's URL.
export function sportPageFetch(base: typeof fetch, url: URL): typeof fetch {
	return scopeSportFetch(base, url.origin, sportOf(url));
}

export function formatPace(speedMps: number | null | undefined): string {
	if (speedMps == null || !Number.isFinite(speedMps) || speedMps <= 0) return '—';
	const seconds = Math.round(1000 / speedMps);
	if (!Number.isFinite(seconds)) return '—';
	return `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')} /km`;
}
