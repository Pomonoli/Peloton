import { m } from '#lib/paraglide/messages.js';
import { signInURL } from '#lib/auth-navigation.js';
import { error, redirect } from '@sveltejs/kit';
import { connectClients, isUnauthenticated, Code, ConnectError } from '#lib/connect.js';
import { ActivityType, Discipline, GearSetBy } from '#lib/proto/cairn/v1/activity_pb.js';
import { enumName, protoDurationToSeconds } from '#lib/proto-helpers.js';
import { gearToView } from '#lib/gear.js';
import { redirectPath, sportPageFetch } from '#lib/sport.js';
import type { PageLoad } from './$types';

// Loads the full activity (including tags) for the edit form, independent
// of the [id] layout's view projection which omits those.
export const load: PageLoad = async ({ fetch, url, params, parent }) => {
	if (!(await parent()).isOwner) redirect(302, redirectPath(url, `/activities/${params.id}`));
	const clients = connectClients(sportPageFetch(fetch, url), url.origin);
	try {
		const [res, gearRes] = await Promise.all([
			clients.activity.getActivity({ id: params.id }),
			clients.gear.listGear({ includeRetired: true }).catch(() => ({ gear: [] }))
		]);
		const a = res.activity;
		if (!a) error(404, m.activity_not_found());
		return {
			gear: gearRes.gear.map(gearToView),
			edit: {
				id: a.id,
				title: a.title,
				description: a.description,
				type: enumName(ActivityType, a.type),
				discipline: enumName(Discipline, a.discipline),
				isVirtual: a.isVirtual,
				isEbike: a.isEbike,
				isCommute: a.isCommute,
				isRace: a.isRace,
				customSubtype: a.customSubtype,
				tags: a.tags ?? [],
				gearId: a.gearId,
				gearSetBy: enumName(GearSetBy, a.gearSetBy) || 'merge',
				distanceM: a.summary?.distanceM ?? null,
				elevationGainM: a.summary?.elevationGainM ?? null,
				movingDurationS: protoDurationToSeconds(a.movingDuration)
			}
		};
	} catch (err) {
		if (isUnauthenticated(err)) redirect(302, signInURL(url));
		if (err instanceof ConnectError && err.code === Code.NotFound)
			error(404, m.activity_not_found());
		throw err;
	}
};
