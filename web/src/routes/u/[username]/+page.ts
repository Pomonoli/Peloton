import { redirect } from '@sveltejs/kit';
import { redirectPath } from '#lib/sport.js';
import type { PageLoad } from './$types';

export const load: PageLoad = ({ params, url }) =>
	redirect(302, redirectPath(url, '/', { member: params.username }));
