import { afterEach, beforeEach, expect, it, vi } from 'vitest';

const current = {
	temperature_2m: 12,
	wind_speed_10m: 23,
	wind_direction_10m: 350
};
const forecast = () => new Response(JSON.stringify({ current }));

beforeEach(() => vi.resetModules());
afterEach(() => {
	vi.unstubAllGlobals();
	vi.useRealTimers();
});

it('coalesces requests, rounds the coordinates and caches a valid forecast', async () => {
	const locate = vi.fn((success) => success({ coords: { latitude: 51.126, longitude: 4.234 } }));
	const request = vi
		.fn<(url: URL, options: RequestInit) => Promise<Response>>()
		.mockImplementation(async () => forecast());
	vi.stubGlobal('navigator', { geolocation: { getCurrentPosition: locate } });
	vi.stubGlobal('fetch', request);
	const { currentWeather, windToward } = await import('./weather.js');
	const expected = { ...current, fallback: false };
	await expect(Promise.all([currentWeather(), currentWeather()])).resolves.toEqual([
		expected,
		expected
	]);
	await expect(currentWeather()).resolves.toEqual(expected);
	expect(locate).toHaveBeenCalledTimes(1);
	expect(request).toHaveBeenCalledExactlyOnceWith(
		expect.objectContaining({ hostname: 'api.open-meteo.com' }),
		expect.objectContaining({ referrerPolicy: 'no-referrer', signal: expect.any(AbortSignal) })
	);
	const url = request.mock.calls[0]![0];
	expect(url.searchParams.get('latitude')).toBe('51.13');
	expect(url.searchParams.get('longitude')).toBe('4.23');
	expect(windToward(350)).toBe(170);
});

it.each(['unavailable', 'denied', 'timeout'])(
	'uses regional weather when geolocation is %s',
	async (mode) => {
		vi.useFakeTimers();
		vi.stubGlobal('navigator', {
			geolocation:
				mode === 'unavailable'
					? undefined
					: {
							getCurrentPosition: vi.fn((_success, failure) => {
								if (mode === 'denied') failure();
							})
						}
		});
		vi.stubGlobal(
			'fetch',
			vi.fn(async () => forecast())
		);
		const { currentWeather } = await import('./weather.js');
		const result = currentWeather();
		await vi.advanceTimersByTimeAsync(5000);
		await expect(result).resolves.toEqual({ ...current, fallback: true });
	}
);

it('rejects upstream errors and incomplete observations, then allows another request', async () => {
	vi.stubGlobal('navigator', {});
	vi.stubGlobal(
		'fetch',
		vi
			.fn()
			.mockResolvedValueOnce(new Response(null, { status: 503 }))
			.mockResolvedValueOnce(new Response('{}'))
			.mockResolvedValueOnce(new Response(JSON.stringify({ current: { temperature_2m: 12 } })))
			.mockResolvedValueOnce(
				new Response(JSON.stringify({ current: { temperature_2m: 12, wind_speed_10m: 10 } }))
			)
			.mockResolvedValueOnce(forecast())
	);
	const { currentWeather } = await import('./weather.js');
	await expect(currentWeather()).rejects.toThrow('Weather request failed');
	for (let i = 0; i < 3; i++) {
		await expect(currentWeather()).rejects.toThrow('Missing current weather');
	}
	await expect(currentWeather()).resolves.toEqual({ ...current, fallback: true });
});
