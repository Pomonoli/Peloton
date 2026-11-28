import { redirect } from '@sveltejs/kit';
import { postSignInPath } from '#lib/auth-navigation.js';
import { connectClients } from '#lib/connect.js';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch, url, parent }) => {
	const { user } = await parent();
	const next = postSignInPath(url.searchParams);
	if (user) {
		// Already authenticated — skip the login page.
		redirect(302, next);
	}

	const clients = connectClients(fetch, url.origin);
	try {
		const res = await clients.auth.getLoginMethods({});
		return {
			next,
			passwordEnabled: res.passwordEnabled,
			webauthnEnabled: res.webauthnEnabled,
			oidcClients: res.oidcClients.map((c) => ({
				id: c.id,
				displayName: c.displayName
			}))
		};
	} catch (err) {
		console.warn('GetLoginMethods failed', err);
		return {
			next,
			passwordEnabled: false,
			webauthnEnabled: false,
			oidcClients: [],
			failed: true
		};
	}
};
