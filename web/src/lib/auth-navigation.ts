import { explicitSport, sportHref } from '#lib/sport.js';

export function signInURL(url: Pick<URL, 'pathname' | 'search'>): string {
	return '/login?next=' + encodeURIComponent(url.pathname + url.search);
}

export function postSignInPath(search: URLSearchParams): string {
	const path = search.get('next') ?? search.get('redirect') ?? '/';
	// Keep client-side passkey navigation subject to the password endpoint's
	// same-origin rules. Browsers rewrite backslashes and strip control characters.
	if (!path.startsWith('/') || path.startsWith('//')) return '/';
	for (const ch of path) {
		if (ch === '\\' || ch.charCodeAt(0) < 32 || ch.charCodeAt(0) === 127) return '/';
	}
	return sportHref(path, explicitSport({ searchParams: search }) ?? 'ride');
}
