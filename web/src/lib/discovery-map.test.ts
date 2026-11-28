import { Point, type Map } from 'maplibre-gl';
import { describe, expect, it, vi } from 'vitest';
import {
	addDiscoveryOverlay,
	addMapNavigation,
	bindMapSelection,
	emptyFeatures,
	mapLongitude,
	nearestMapLine,
	showDiscoveryLocation,
	showDiscoveryTrack
} from './discovery-map.js';

vi.mock('maplibre-gl', async (original) => ({
	...(await original<typeof import('maplibre-gl')>()),
	NavigationControl: class TestNavigationControl {}
}));
vi.mock('./appearance.js', () => ({ appearanceColor: () => '#112233' }));

function mapFixture() {
	const canvas = new EventTarget();
	const setAttribute = vi.fn();
	const setData = vi.fn();
	const map = {
		getLayer: vi.fn().mockReturnValue({}),
		queryRenderedFeatures: vi.fn(),
		project: vi.fn(([x, y]: [number, number]) => new Point(x, y)),
		unproject: vi.fn((p: Point | [number, number]) => ({
			lng: 'x' in p ? p.x : p[0],
			lat: 'y' in p ? p.y : p[1]
		})),
		getCanvas: () => Object.assign(canvas, { setAttribute }),
		getCenter: () => [12, 24],
		on: vi.fn(),
		touchZoomRotate: { disableRotation: vi.fn() },
		addControl: vi.fn(),
		addSource: vi.fn(),
		addLayer: vi.fn(),
		getSource: vi.fn().mockReturnValue({ setData })
	};
	return { map, asMap: map as unknown as Map, canvas, setData, setAttribute };
}

const line = (density: number, y: number) => ({
	properties: { density },
	geometry: {
		type: 'LineString',
		coordinates: [
			[-3, y],
			[4, y]
		]
	}
});

describe('map discoveries', () => {
	it('uses the closest rendered line and density when distances tie', () => {
		const { map, asMap } = mapFixture();
		const closest = line(1, 1);
		const tied = {
			properties: { density: 4 },
			geometry: {
				type: 'MultiLineString',
				coordinates: [
					[
						[0, -1],
						[0, -1],
						[4, -1]
					]
				]
			}
		};
		map.queryRenderedFeatures.mockReturnValue([
			{ geometry: { type: 'Point', coordinates: [1, 1] } },
			tied,
			closest,
			line(25, 5)
		]);
		expect(nearestMapLine(asMap, new Point(1, 0), 'heatmap')).toEqual({
			feature: tied,
			location: { lng: 1, lat: -1 }
		});
		expect(nearestMapLine(asMap, new Point(1, 20), 'heatmap')).toBeUndefined();
		map.getLayer.mockReturnValue(null);
		expect(nearestMapLine(asMap, new Point(1, 0), 'missing')).toBeUndefined();
	});

	it('selects with click and Enter while keeping other keys available to the map', () => {
		const { map, asMap, canvas, setAttribute } = mapFixture();
		const select = vi.fn();
		addMapNavigation(asMap);
		addMapNavigation(asMap, 'bottom-right');
		expect(map.touchZoomRotate.disableRotation).toHaveBeenCalledTimes(2);
		expect(map.addControl.mock.calls.map((call) => call[1])).toEqual(['top-right', 'bottom-right']);
		bindMapSelection(asMap, select);
		expect(setAttribute).toHaveBeenCalledWith('aria-keyshortcuts', 'Enter');
		const click = map.on.mock.calls[0]?.[1];
		click({ point: new Point(4, 6) });
		canvas.dispatchEvent(Object.assign(new Event('keydown'), { key: 'Escape' }));
		const enter = Object.assign(new Event('keydown', { cancelable: true }), { key: 'Enter' });
		canvas.dispatchEvent(enter);
		expect(enter.defaultPrevented).toBe(true);
		expect(select.mock.calls).toEqual([[new Point(4, 6)], [new Point(12, 24)]]);
	});

	it('updates and clears overlays, keeping route arms together at the antimeridian', () => {
		const { map, asMap, setData } = mapFixture();
		addDiscoveryOverlay(asMap, 'light');
		addDiscoveryOverlay(asMap, 'dark');
		expect(map.addSource.mock.calls.map((call) => call[0])).toEqual([
			'discovery-track',
			'discovery-location',
			'discovery-track',
			'discovery-location'
		]);
		expect(map.addLayer.mock.calls.map((call) => call[0].id)).toEqual([
			'discovery-casing',
			'discovery-highlight',
			'discovery-pin',
			'discovery-casing',
			'discovery-highlight',
			'discovery-pin'
		]);
		showDiscoveryLocation(asMap, [10, 20]);
		expect(setData.mock.lastCall?.[0].features[0].geometry).toEqual({
			type: 'Point',
			coordinates: [10, 20]
		});
		showDiscoveryLocation(asMap, null);
		expect(setData).toHaveBeenLastCalledWith(emptyFeatures);
		showDiscoveryTrack(asMap, [
			[[179, 2]],
			[
				[179, 2],
				[-179, 3]
			]
		]);
		expect(setData.mock.lastCall?.[0].features).toEqual([
			{
				type: 'Feature',
				properties: {},
				geometry: {
					type: 'LineString',
					coordinates: [
						[179, 2],
						[181, 3]
					]
				}
			}
		]);
		expect(mapLongitude(179, -179)).toBe(-181);
		map.getSource.mockReturnValue(undefined);
		showDiscoveryLocation(asMap, null);
		showDiscoveryLocation(null, null);
		expect(setData).toHaveBeenCalledTimes(3);
	});
});
