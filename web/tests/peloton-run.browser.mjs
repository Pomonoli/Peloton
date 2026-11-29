// Exercise sport switching on the production static bundle. PostgreSQL tests
// assert the API scopes and derived data behind these fixture responses.
import assert from 'node:assert/strict';
import { resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { chromium } from 'playwright-core';

const origin = 'http://peloton-run.test';
const build = fileURLToPath(new URL('../build/', import.meta.url));
const browser = await chromium.launch({
	executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE
});
const user = {
	id: 'alex',
	username: 'alex',
	displayName: 'Alex',
	emailVerified: true
};

try {
	for (const { width, height } of [
		{ width: 360, height: 720 },
		{ width: 834, height: 1112 },
		{ width: 1440, height: 900 }
	]) {
		for (const colorScheme of ['light', 'dark']) {
			const context = await browser.newContext({ viewport: { width, height }, colorScheme });
			try {
				await verifySports(context, colorScheme);
			} finally {
				await context.close();
			}
		}
	}
	console.log('Peloton sport switching passed at all 6 viewport and theme combinations.');
} finally {
	await browser.close();
}

async function verifySports(context, colorScheme) {
	const page = await context.newPage();
	let releaseCycling;
	const pendingCycling = new Promise((resolve) => (releaseCycling = resolve));
	let slowNextCycling = false;
	await page.route('**/*', async (route) => {
		const url = new URL(route.request().url());
		if (url.origin !== origin) return route.abort();
		const path = url.pathname;
		const running =
			(url.searchParams.get('sport') ?? route.request().headers()['x-peloton-sport']) === 'run';
		const workout = {
			id: running ? 'forest-run' : 'canal-ride',
			title: running ? 'Forest run' : 'Canal ride',
			type: running ? 'run' : 'ride',
			start_time: '2026-11-20T10:00:00Z',
			distance_m: running ? 5000 : 40000,
			moving_duration_s: running ? 1620 : 4000,
			elapsed_duration_s: running ? 1700 : 4100,
			avg_speed_mps: running ? 5000 / 1620 : 10,
			elevation_gain_m: 75
		};
		if (path === '/api/overview') {
			if (!running && slowNextCycling) {
				slowNextCycling = false;
				await pendingCycling;
			}
			const totals = {
				count: 1,
				distance_m: workout.distance_m,
				moving_s: workout.moving_duration_s,
				elevation_gain_m: 75
			};
			return route.fulfill({
				json: {
					totals,
					by_sport: [{ value: workout.type, count: 1 }],
					recent: [workout],
					cycling_weeks: [],
					this_week: totals,
					last_week: totals
				}
			});
		}
		if (path === '/cairn.v1.AuthService/GetCurrentUser') {
			return route.fulfill({ json: { user, permissions: [] } });
		}
		if (path === '/cairn.v1.ActivityService/GetActivity') {
			const run = route.request().postDataJSON().id === 'forest-run';
			return route.fulfill({
				json: {
					activity: {
						id: run ? 'forest-run' : 'canal-ride',
						title: run ? 'Forest run' : 'Canal ride',
						type: run ? 'ACTIVITY_TYPE_RUN' : 'ACTIVITY_TYPE_RIDE',
						userId: user.id,
						startTime: workout.start_time,
						elapsedDuration: '1700s',
						movingDuration: '1620s',
						summary: { distanceM: 5000, avgSpeedMps: 5000 / 1620 }
					}
				}
			});
		}
		if (path.startsWith('/api/') || path.startsWith('/cairn.v1.')) {
			return route.fulfill({ json: {} });
		}
		return route.fulfill({
			path: resolve(
				build,
				route.request().resourceType() === 'document' ? 'index.html' : '.' + path
			)
		});
	});
	await page.goto(origin + '/');
	await page.getByText('Canal ride', { exact: true }).waitFor();
	assert.equal(await page.locator('html').getAttribute('data-theme'), colorScheme);
	await seeLayout(page, 'ride');

	slowNextCycling = true;
	await page.reload();
	await switchFromMenu(page, 'Peloton Run');
	await page.waitForURL(/sport=run/);
	await page.getByText('Forest run', { exact: true }).waitFor();
	releaseCycling();
	assert.equal(await page.getByText('Canal ride', { exact: true }).count(), 0);
	await seeLayout(page, 'run');

	await page.reload();
	await page.getByText('Forest run', { exact: true }).waitFor();
	await page.goto(origin + '/');
	await page.waitForURL(/sport=run/);
	await page.getByText('Forest run', { exact: true }).waitFor();

	await page.goto(origin + '/activities/forest-run');
	await page.waitForURL(/activities\/forest-run\?sport=run/);
	await page.getByRole('heading', { name: 'Forest run' }).waitFor();
	await page.getByText('5:24 /km', { exact: true }).first().waitFor();
	await seeLayout(page, 'run');

	await switchFromMenu(page, 'Peloton Cycling');
	await page.getByText('Canal ride', { exact: true }).waitFor();
	assert.equal(new URL(page.url()).searchParams.has('sport'), false);
	await seeLayout(page, 'ride');
}

async function switchFromMenu(page, name) {
	await page.getByRole('button', { name: 'Profile menu', exact: true }).click();
	await page.getByRole('link', { name, exact: true }).click();
}

async function seeLayout(page, sport) {
	await page.locator(`html[data-sport="${sport}"]`).waitFor();
	assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true);
	if (sport === 'run') {
		assert.match(
			await page
				.locator('html')
				.evaluate((el) => getComputedStyle(el).getPropertyValue('--accent-primary').trim()),
			/^(#10b981|#087456)$/i
		);
	}
}
