import { redirect } from '@sveltejs/kit';
import { signInURL } from '#lib/auth-navigation.js';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ url, parent }) => {
	if (!(await parent()).user) redirect(302, signInURL(url));
};
