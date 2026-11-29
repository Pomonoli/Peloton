import { redirect } from '@sveltejs/kit';
import { sportHref, sportOf } from '#lib/sport.js';
import type { PageLoad } from './$types';

export const load: PageLoad = ({ url }) => {
	if (sportOf(url) === 'run') redirect(307, sportHref('/routes/running', 'run'));
};
