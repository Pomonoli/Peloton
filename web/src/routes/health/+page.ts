import { signInURL } from '#lib/auth-navigation.js';
import { redirect } from '@sveltejs/kit';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent, url }) => {
	const { user } = await parent();
	if (!user) redirect(302, signInURL(url));
	if (url.searchParams.has('member')) redirect(302, '/health');
	return {};
};
