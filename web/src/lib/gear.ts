import { GearKind, type Gear, type GearExternalRef } from '#lib/proto/cairn/v1/gear_pb.js';
import { protoTimestampToISO } from '#lib/proto-helpers.js';
import { m } from '#lib/paraglide/messages.js';
import { connectClients } from '#lib/connect.js';
import { scopeSportFetch } from '#lib/sport.js';

// Gear helpers shared by the gear page, the pickers and the filter bar.
// Mirrors the domain's preferred equipment kind and assignment rules.

export type GearKindName = 'bike' | 'shoe' | 'other';

export const GEAR_KINDS: GearKindName[] = ['bike', 'shoe', 'other'];

export function gearKindLabel(k: string): string {
	switch (k) {
		case 'bike':
			return m.gear_kind_bike();
		case 'shoe':
			return m.gear_kind_shoe();
		default:
			return m.gear_kind_other();
	}
}

export function kindForType(type: string): GearKindName {
	switch (type) {
		case 'ride':
			return 'bike';
		case 'run':
		case 'walk':
		case 'hike':
			return 'shoe';
		default:
			return 'other';
	}
}

export function kindName(k: GearKind): GearKindName {
	switch (k) {
		case GearKind.BIKE:
			return 'bike';
		case GearKind.SHOE:
			return 'shoe';
		default:
			return 'other';
	}
}

export function kindValue(name: string): GearKind {
	switch (name) {
		case 'bike':
			return GearKind.BIKE;
		case 'shoe':
			return GearKind.SHOE;
		default:
			return GearKind.OTHER;
	}
}

// The plain shape pages keep in state (no bigint, no proto classes).
export interface GearView {
	id: string;
	kind: GearKindName;
	name: string;
	brand: string;
	model: string;
	notes: string;
	weightKg?: number | undefined;
	purchaseDate: string;
	retired: boolean;
	retiredAt: string;
	totalDistanceM: number;
	totalMovingS: number;
	activityCount: number;
	refs: GearRefView[];
}

export interface GearRefView {
	provider: string;
	externalAccountId: string;
	externalId: string;
	providerName: string;
	providerDistanceM: number | null;
	primary: boolean;
	gearId: string;
	kind: GearKindName;
	brand: string;
	model: string;
	description: string;
	retired: boolean;
	lastSeenAt: string;
}

export function gearToView(g: Gear): GearView {
	return {
		id: g.id,
		kind: kindName(g.kind),
		name: g.name,
		brand: g.brand,
		model: g.model,
		notes: g.notes,
		weightKg: g.weightKg,
		purchaseDate: g.purchaseDate,
		retired: g.retired,
		retiredAt: g.retiredAt ? protoTimestampToISO(g.retiredAt) : '',
		totalDistanceM: g.totalDistanceM,
		totalMovingS: Number(g.totalMovingS),
		activityCount: Number(g.activityCount),
		refs: g.externalRefs.map(refToView)
	};
}

export function refToView(r: GearExternalRef): GearRefView {
	return {
		provider: r.provider,
		externalAccountId: r.externalAccountId,
		externalId: r.externalId,
		providerName: r.providerName,
		providerDistanceM: r.providerDistanceM ?? null,
		primary: r.primary,
		gearId: r.gearId,
		kind: kindName(r.kind),
		brand: r.brand,
		model: r.model,
		description: r.description,
		retired: r.retired,
		lastSeenAt: protoTimestampToISO(r.lastSeenAt)
	};
}

// Display label: "Canyon Grail" falls back to the name alone.
export function gearLabel(g: Pick<GearView, 'name' | 'brand' | 'model'>): string {
	const detail = [g.brand, g.model].filter(Boolean).join(' ');
	return detail && detail !== g.name ? `${g.name} (${detail})` : g.name;
}

// Both sports' gear is loaded once for the form. The picker can switch
// immediately once the results arrive, without racing requests for each edit.
export async function loadActivityGear(
	fetchFn: typeof fetch,
	origin: string,
	includeRetired = false
) {
	const gear = await Promise.all(
		(['ride', 'run'] as const).map((sport) =>
			connectClients(scopeSportFetch(fetchFn, origin, sport), origin)
				.gear.listGear({ includeRetired })
				.then((response) => response.gear.map(gearToView))
				.catch(() => [])
		)
	);
	return [...new Map(gear.flat().map((item) => [item.id, item])).values()];
}

export function supportsActivityType(kind: GearKindName, type: string): boolean {
	return !(kind === 'bike' && type === 'run') && !(kind === 'shoe' && type === 'ride');
}

// pickerOptions lists gear for an activity of `type`: matching kind first,
// other kinds after a divider, retired gear only when it is the current
// choice (it stays attached, it just is not offered any more).
export function pickerOptions(
	gear: GearView[],
	type: string,
	currentId: string
): { matching: GearView[]; others: GearView[] } {
	const kind = kindForType(type);
	const visible = gear.filter(
		(g) => supportsActivityType(g.kind, type) && (!g.retired || g.id === currentId)
	);
	return {
		matching: visible.filter((g) => g.kind === kind),
		others: visible.filter((g) => g.kind !== kind)
	};
}
