import type { Map } from 'maplibre-gl';
import { expect, it, vi } from 'vitest';
import { addTerritoryLayers, territoryBounds, type Territory } from './territory-map.js';

function territory(features: Territory['geojson']['features']): Territory {
	return { version: 'one', legend: [], geojson: { type: 'FeatureCollection', features } };
}

it('bounds polygons across the antimeridian and skips empty or incomplete rings', () => {
	expect(territoryBounds(territory([]))).toBeNull();
	const data = territory([
		{
			type: 'Feature',
			properties: {},
			geometry: { type: 'Polygon', coordinates: [[], [[50, 50]]] }
		},
		{
			type: 'Feature',
			properties: {},
			geometry: { type: 'Polygon', coordinates: [[[179], [], [179, 6], [179.5, 7]]] }
		},
		{
			type: 'Feature',
			properties: {},
			geometry: {
				type: 'MultiPolygon',
				coordinates: [
					[],
					[
						[
							[-179, 5],
							[-178, 8]
						]
					]
				]
			}
		}
	]);
	expect(territoryBounds(data)?.toArray()).toEqual([
		[179, 5],
		[182, 8]
	]);
});

it('draws territory below roads or labels, including when there is no overlay layer', () => {
	for (const [layers, before, dark, color] of [
		[[{ id: 'background', type: 'background' }], undefined, false, '#25364c'],
		[[{ id: 'road', type: 'line', 'source-layer': 'transportation' }], 'road', true, '#e2e8f0'],
		[[{ id: 'label', type: 'symbol' }], 'label', false, '#25364c']
	] as const) {
		const addLayer = vi.fn();
		const map = { getStyle: () => ({ layers }), addSource: vi.fn(), addLayer };
		addTerritoryLayers(map as unknown as Map, dark);
		expect(map.addSource).toHaveBeenCalledWith('territory', {
			type: 'geojson',
			data: { type: 'FeatureCollection', features: [] }
		});
		expect(addLayer).toHaveBeenCalledTimes(2);
		expect(addLayer).toHaveBeenNthCalledWith(
			1,
			expect.objectContaining({ id: 'territory-fill' }),
			before
		);
		expect(addLayer).toHaveBeenNthCalledWith(
			2,
			expect.objectContaining({
				id: 'territory-outline',
				paint: expect.objectContaining({ 'line-color': color })
			}),
			before
		);
	}
});
