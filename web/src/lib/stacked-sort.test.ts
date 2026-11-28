import { expect, it } from 'vitest';
import { compareSortedValues, promoteSort } from './stacked-sort.js';

it('promotes a column while preserving prior criteria and toggles the primary', () => {
	const speed = promoteSort([], 'speed' as 'speed' | 'kom');
	const kom = promoteSort(speed, 'kom');
	expect(kom).toEqual([{ column: 'kom', direction: 'asc' }, ...speed]);
	expect(promoteSort(kom, 'kom')).toEqual([{ column: 'kom', direction: 'desc' }, ...speed]);
	expect(promoteSort(kom, 'speed')).toEqual([...speed, { column: 'kom', direction: 'asc' }]);
	expect(compareSortedValues(100, 9, 'asc')).toBeGreaterThan(0);
	expect(compareSortedValues(null, 9, 'desc')).toBeGreaterThan(0);
});

it('sorts names and numbers in either direction, with absent values last', () => {
	expect(compareSortedValues('Alp', 'Zolder', 'asc')).toBeLessThan(0);
	expect(compareSortedValues('Alp', 'Zolder', 'desc')).toBeGreaterThan(0);
	expect(compareSortedValues(10, 20, 'desc')).toBeGreaterThan(0);
	expect(compareSortedValues('Alp', undefined, 'asc')).toBeLessThan(0);
	expect(compareSortedValues(null, undefined, 'asc')).toBe(0);

	const descending = [{ column: 'name', direction: 'desc' }] as const;
	expect(promoteSort([...descending], 'name')).toEqual([{ column: 'name', direction: 'asc' }]);
});
