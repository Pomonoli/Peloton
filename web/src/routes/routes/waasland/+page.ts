import { redirect } from '@sveltejs/kit';
import { redirectPath, sportOf } from '#lib/sport.js';
import type { PageLoad } from './$types';

export const load: PageLoad = ({ url }) => {
	if (sportOf(url) === 'run') redirect(307, redirectPath(url, '/routes/running'));
};
