import { signInURL } from '#lib/auth-navigation.js';
import { redirect } from '@sveltejs/kit';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ url, parent }) => {
	const { user } = await parent();
	if (!user) {
		redirect(302, signInURL(url));
	}
	return { user };
};
