import { signInURL } from '#lib/auth-navigation.js';
import { redirect } from '@sveltejs/kit';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent, params, url }) => {
	if (!(await parent()).user) {
		redirect(302, signInURL(url));
	}
	return { routeId: params.id };
};
