import { redirect } from '@sveltejs/kit';
import { redirectPath } from '#lib/sport.js';
import type { PageLoad } from './$types';

export const load: PageLoad = ({ url }) => redirect(302, redirectPath(url, '/settings'));
