import { connectClients, isUnauthenticated } from '#lib/connect.js';
import {
	type User,
	UserRole,
	UnitSystem,
	DateFormat,
	TimeFormat
} from '#lib/proto/cairn/v1/auth_pb.js';
import { error } from '@sveltejs/kit';
import { m } from '#lib/paraglide/messages.js';
import type { LayoutLoad } from './$types';

// The whole app is a client-rendered SPA: prod ships as a static bundle
// embedded in the Go binary (no Node server), and dev matches that so the
// two render identically. Loads therefore run only in the browser.
export const ssr = false;
export const prerender = false;

// Resolves the currently-logged-in user once and threads it into every
// page via layout data. Unauthenticated visitors get `user: null` — pages
// render the public skeleton or redirect to /login as appropriate.
export const load: LayoutLoad = async ({ fetch, url }) => {
	const clients = connectClients(fetch, url.origin);
	try {
		const res = await clients.auth.getCurrentUser({}, { timeoutMs: 8000 });
		return {
			user: userToView(res.user),
			permissions: res.permissions ?? []
		};
	} catch (err) {
		if (isUnauthenticated(err)) {
			return { user: null, permissions: [] };
		}
		error(503, m.connection_unavailable());
	}
};

export interface UserView {
	id: string;
	username: string;
	email: string;
	emailVerified: boolean;
	displayName: string;
	avatarUrl?: string;
	role: 'user' | 'admin' | 'unknown';
	units: 'metric' | 'imperial';
	dateFormat: '' | 'iso' | 'us' | 'eu';
	// Forward the stored API preference unchanged when saving other display settings.
	timeFormat: TimeFormat;
}

function dateFmt(d: DateFormat): UserView['dateFormat'] {
	switch (d) {
		case DateFormat.ISO:
			return 'iso';
		case DateFormat.US:
			return 'us';
		case DateFormat.EU:
			return 'eu';
		default:
			return '';
	}
}

function userToView(u: User | undefined): UserView | null {
	if (!u) return null;
	return {
		id: u.id,
		username: u.username,
		email: u.email,
		emailVerified: u.emailVerified,
		displayName: u.displayName,
		avatarUrl: u.avatarUrl ?? '',
		role: u.role === UserRole.ADMIN ? 'admin' : u.role === UserRole.USER ? 'user' : 'unknown',
		units: u.units === UnitSystem.IMPERIAL ? 'imperial' : 'metric',
		dateFormat: dateFmt(u.dateFormat),
		timeFormat: u.timeFormat
	};
}
