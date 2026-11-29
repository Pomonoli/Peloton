// Exercise sport switching on the production static bundle. PostgreSQL tests
// assert the API scopes and derived data behind these fixture responses.
import assert from 'node:assert/strict';
import { resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { chromium } from 'playwright-core';

const origin = 'http://peloton-run.test';
const build = fileURLToPath(new URL('../build/', import.meta.url));
const browser = await chromium.launch({
	executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE,
	args: ['--enable-unsafe-swiftshader']
});
const user = {
	id: 'alex',
	username: 'alex',
	displayName: 'Alex',
	emailVerified: true
};
const nick = {
	id: 'nick',
	username: 'nick',
	display_name: 'Nick',
	activity_count: 1,
	cycling_distance_m: 5000
};
const emptyMap = { type: 'FeatureCollection', features: [] };
const basemap = {
	version: 8,
	sources: { fixture: { type: 'geojson', data: emptyMap } },
	layers: [{ id: 'background', type: 'background', paint: { 'background-color': '#343434' } }]
};

try {
	for (const { width, height } of [
		{ width: 360, height: 720 },
		{ width: 834, height: 1112 },
		{ width: 1440, height: 900 }
	]) {
		for (const colorScheme of ['light', 'dark']) {
			const context = await browser.newContext({
				viewport: { width, height },
				colorScheme,
				timezoneId: colorScheme === 'light' ? 'Europe/Brussels' : 'America/Los_Angeles',
				hasTouch: width < 768
			});
			try {
				await verifySports(context, colorScheme, width);
			} catch (error) {
				throw new Error(`Sport navigation at ${width}px in ${colorScheme} mode`, { cause: error });
			} finally {
				await context.close();
			}
		}
	}
	console.log('Peloton sport switching passed at all 6 viewport and theme combinations.');
	console.log('Member navigation passed in both sports on mobile and desktop.');
} finally {
	await browser.close();
}

function workoutFor(running, viewingNick) {
	return {
		id: (viewingNick ? 'nick-' : '') + (running ? 'forest-run' : 'canal-ride'),
		title: (viewingNick ? 'Nick’s ' : '') + (running ? 'Forest run' : 'Canal ride'),
		type: running ? 'run' : 'ride',
		start_time: '2026-11-20T10:00:00Z',
		distance_m: running ? 5000 : 40000,
		moving_duration_s: running ? 1620 : 4000,
		elapsed_duration_s: running ? 1700 : 4100,
		avg_speed_mps: running ? 5000 / 1620 : 10,
		elevation_gain_m: 75
	};
}

function statsWorkouts(workout, year) {
	const older = {
		...workout,
		id: workout.id + '-2025',
		title: workout.title + ' in 2025',
		start_time: '2025-11-20T10:00:00Z',
		distance_m: workout.distance_m * 0.4,
		moving_duration_s: workout.moving_duration_s / 2,
		avg_speed_mps: workout.avg_speed_mps * 0.8
	};
	return [workout, older].filter((item) => !year || item.start_time.startsWith(year));
}

function statsFixture(workout, year, running) {
	const activities = statsWorkouts(workout, year);
	const by_year = activities.map((item) => ({
		year: Number(item.start_time.slice(0, 4)),
		count: 1,
		distance_m: item.distance_m,
		moving_s: item.moving_duration_s,
		elevation_gain_m: item.elevation_gain_m
	}));
	const totals = {
		count: activities.length,
		distance_m: activities.reduce((sum, item) => sum + item.distance_m, 0),
		moving_s: activities.reduce((sum, item) => sum + item.moving_duration_s, 0),
		elevation_gain_m: activities.length * workout.elevation_gain_m
	};
	return {
		totals,
		// The last workout from 2024 was removed after the year list loaded.
		by_year: year ? by_year : [...by_year, { ...by_year[0], year: 2024 }],
		records: { longest_distance: activities[0] ?? null, longest_duration: activities[0] ?? null },
		sport_totals: activities.length
			? [{ value: workout.type, ...totals, speed_kmh: (3.6 * totals.distance_m) / totals.moving_s }]
			: [],
		running_periods: running
			? by_year.flatMap((row) => {
					const starts = {
						month: row.year + '-11-01',
						week: row.year === 2026 ? '2026-11-16' : '2025-11-17',
						year: row.year + '-01-01'
					};
					return Object.entries(starts).map(([period, start]) => ({
						period,
						start,
						count: row.count,
						distance_m: row.distance_m,
						average_pace_s_per_km: (1000 * row.moving_s) / row.distance_m
					}));
				})
			: []
	};
}

async function verifySports(context, colorScheme, width) {
	const page = await context.newPage();
	page.setDefaultTimeout(10000);
	const errors = [];
	page.on('pageerror', (error) => errors.push(error.message));
	let releaseCycling;
	const pendingCycling = new Promise((resolve) => (releaseCycling = resolve));
	let slowNextCycling = false;
	let holdMember;
	let signedIn = true;
	let account = { ...user };
	let merged = false;
	const reclassified = new Map();
	await page.route('**/*', async (route) => {
		const url = new URL(route.request().url());
		if (url.hostname === 'tiles.openfreemap.org') return route.fulfill({ json: basemap });
		if (url.origin !== origin) return route.abort();
		const path = url.pathname;
		const running = requestSport(route.request()) === 'run';
		const workout = workoutFor(running, url.searchParams.get('member') === 'nick');
		const year = url.searchParams.get('year');
		const totals = {
			count: 1,
			distance_m: workout.distance_m,
			moving_s: workout.moving_duration_s,
			elevation_gain_m: 75
		};
		if (path === '/api/overview') {
			if (!running && slowNextCycling) {
				slowNextCycling = false;
				await pendingCycling;
			}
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
			return signedIn
				? route.fulfill({ json: { user: account, permissions: [] } })
				: route.fulfill({ status: 401, json: { code: 'unauthenticated' } });
		}
		if (path === '/cairn.v1.AuthService/UpdateUserPreferences') {
			account = { ...account, ...route.request().postDataJSON() };
			return route.fulfill({ json: { user: account } });
		}
		if (path === '/api/activities/manual') {
			const { type } = route.request().postDataJSON();
			return route.fulfill({ json: { activity_id: type === 'run' ? 'forest-run' : 'canal-ride' } });
		}
		if (path === '/cairn.v1.ActivityService/UpdateActivity') {
			const { id, type, gearId } = route.request().postDataJSON();
			reclassified.set(id, { type, gearId });
			return route.fulfill({ json: {} });
		}
		if (path === '/api/review-queue') {
			const item = (id, title, duplicate_of) => ({
				id,
				title,
				duplicate_of,
				kind: 'duplicate',
				type: 'ride',
				start_time: '2026-01-01T00:45:00Z'
			});
			const items = merged
				? [item('third', 'Third recording', 'first')]
				: [item('second', 'Second recording', 'first'), item('third', 'Third recording', 'second')];
			return route.fulfill({ json: { items } });
		}
		if (path === '/api/activities/merge') {
			merged = true;
			return route.fulfill({ json: { merged: true } });
		}
		if (path === '/cairn.v1.ActivityService/GetActivity') {
			const { id } = route.request().postDataJSON();
			const member = id.startsWith('nick-');
			const updated = reclassified.get(id);
			const run = updated ? updated.type === 'ACTIVITY_TYPE_RUN' : id.endsWith('forest-run');
			const activity = workoutFor(run, member);
			return route.fulfill({
				json: {
					activity: {
						id,
						title: activity.title,
						type: run ? 'ACTIVITY_TYPE_RUN' : 'ACTIVITY_TYPE_RIDE',
						gearId: updated?.gearId ?? (run ? 'run-gear' : 'ride-gear'),
						userId: member ? nick.id : user.id,
						startTime: workout.start_time,
						elapsedDuration: activity.elapsed_duration_s + 's',
						movingDuration: activity.moving_duration_s + 's',
						summary: { distanceM: activity.distance_m, avgSpeedMps: activity.avg_speed_mps }
					}
				}
			});
		}
		if (path === '/api/members/nick' && holdMember) {
			const pending = holdMember;
			await pending.release;
			await route.fulfill({ json: nick }).catch(() => {});
			pending.complete();
			return;
		}
		const segment = {
			id: 'nick-segment',
			name: running ? 'Park running segment' : 'Canal cycling segment',
			activity_type: workout.type,
			distance_m: 1000
		};
		const fixtures = {
			'/api/members/nick': nick,
			'/api/riders': {
				members: [
					{ ...nick, id: user.id, username: user.username, display_name: user.displayName },
					{ ...nick, latest_ride: workoutFor(running, true) }
				]
			},
			'/api/activities/feed': {
				total: 1,
				matched: 1,
				activities: [workout],
				facets: { types: [], disciplines: [], years: [] }
			},
			'/api/stats': statsFixture(workout, year, running),
			'/api/stats/speed-distance': statsWorkouts(workout, year).map((item) => ({
				id: item.id,
				title: item.title,
				start: item.start_time,
				distance_km: item.distance_m / 1000,
				speed_kmh: item.avg_speed_mps * 3.6
			})),
			'/api/records': {
				records: [
					{
						activity_type: workout.type,
						metric: 'speed',
						window_kind: 'duration',
						window_value: 60,
						achieved_value: workout.avg_speed_mps,
						activity_id: workout.id,
						timestamp: workout.start_time
					}
				]
			},
			'/api/segments/catalog': { segments: [segment] },
			'/api/segments/nick-segment': { segment, efforts: [] },
			'/api/segments/nick-segment/leaderboard': { entries: [] },
			'/api/head-to-head': { first: { ...user, display_name: 'Alex' }, opponent: nick },
			'/api/routes': { routes: [], total: 0 },
			'/api/athlete/metrics': { specs: [], entries: [] },
			'/cairn.v1.AuthService/GetLoginMethods': { passwordEnabled: true },
			'/cairn.v1.GearService/ListGear': {
				gear: [
					{
						id: workout.type + '-gear',
						kind: running ? 'GEAR_KIND_SHOE' : 'GEAR_KIND_BIKE',
						name: running ? 'Trail shoes' : 'Touring bike',
						purchaseDate: '2026-01-01'
					}
				]
			}
		};
		if (path.startsWith('/api/activities/heatmap')) {
			return route.fulfill({
				json: {
					geojson: emptyMap,
					matched: 0,
					with_track: 0,
					legend: [],
					facets: { types: [], disciplines: [], years: [] }
				}
			});
		}
		if (path in fixtures) return route.fulfill({ json: fixtures[path] });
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

	if (width !== 834) {
		await verifyMemberProfile(page, 'run', width, (pending) => (holdMember = pending));
		await verifyLoginReturn(page, (value) => (signedIn = value));
	}
	await switchFromMenu(page, 'Peloton Cycling');
	await page.getByText('Canal ride', { exact: true }).waitFor();
	assert.equal(new URL(page.url()).searchParams.has('sport'), false);
	await seeLayout(page, 'ride');
	if (width !== 834) {
		await page.goBack();
		await page.waitForURL((url) => url.searchParams.get('sport') === 'run');
		await seeLayout(page, 'run');
		await page.goForward();
		await page.getByText('Canal ride', { exact: true }).waitFor();
		await seeLayout(page, 'ride');
		await verifyMemberProfile(page, 'ride', width, (pending) => (holdMember = pending));
	}
	if (width === 1440) await verifyFunctionalCorrections(page, colorScheme);
	assert.deepEqual(errors, []);
}

function requestSport(request) {
	return new URL(request.url()).searchParams.get('sport') ?? request.headers()['x-peloton-sport'];
}

async function scopedRequest(page, sport, path, action, member) {
	const [response] = await Promise.all([
		page.waitForResponse(
			(response) => {
				const url = new URL(response.url());
				return (
					url.pathname === path &&
					(member === undefined || url.searchParams.get('member') === member)
				);
			},
			{ timeout: 15000 }
		),
		action()
	]);
	assert.equal(requestSport(response.request()), sport, path);
}

async function verifyMemberProfile(page, sport, width, holdMember) {
	const mobile = width < 768;
	const running = sport === 'run';
	const workout = workoutFor(running, true);
	const otherWorkout = workoutFor(!running, true);
	const memberIndicator = page.getByText('Viewing Nick', { exact: true }).filter({ visible: true });
	const primary = page.locator(mobile ? '.mobile-tabbar' : '.app-sidebar');

	async function navigate(path, section, member = 'nick') {
		const link = page
			.locator(
				`:is(.app-sidebar, .mobile-tabbar, .mobile-subnav) :is(a[href="${path}"], a[href^="${path}?"]):visible`
			)
			.first();
		if (mobile && !(await link.count())) {
			await primary.getByRole('link', { name: section, exact: true }).click();
			await page.locator('.mobile-subnav').waitFor();
		}
		await link.click();
		await page.waitForURL((url) => {
			const viewed = url.searchParams.get(path === '/head-to-head' ? 'viewing' : 'member');
			return url.pathname === path && (member === null || viewed === member);
		});
		await seeLayout(page, sport);
	}

	await navigate('/riders', 'Social', null);
	const nickProfile = page.getByRole('link', { name: /^Nick\b/ }).first();
	await nickProfile.waitFor();
	const profileURL = new URL(await nickProfile.getAttribute('href'), origin);
	assert.equal(profileURL.pathname, '/u/nick');
	assert.equal(profileURL.searchParams.get('sport'), running ? 'run' : null);
	await scopedRequest(page, sport, '/api/overview', () => nickProfile.click(), 'nick');
	await page.waitForURL((url) => url.pathname === '/' && url.searchParams.get('member') === 'nick');
	await memberIndicator.waitFor();
	await page.getByText(workout.title, { exact: true }).first().waitFor();
	await seeLayout(page, sport);

	await scopedRequest(page, sport, '/api/activities/feed', () => navigate('/activities'), 'nick');
	await page
		.locator('main')
		.getByRole('link', { name: new RegExp(workout.title) })
		.first()
		.click();
	await page.getByRole('heading', { name: workout.title }).waitFor();
	await page
		.getByText(running ? '5:24 /km' : '36.00 km/h', { exact: true })
		.first()
		.waitFor();
	await memberIndicator.waitFor();
	await seeLayout(page, sport);

	await scopedRequest(page, sport, '/api/stats', () => navigate('/stats', 'Insights'), 'nick');
	await verifyStatsYears(page, workout, sport);
	await seeLayout(page, sport);
	await scopedRequest(page, sport, '/api/records', () => navigate('/records', 'Insights'), 'nick');
	const record = page
		.locator('main')
		.getByText(running ? '5:24 /km' : '36 km/h', { exact: true })
		.first();
	await record.waitFor();
	await page.reload();
	await record.waitFor();
	await memberIndicator.waitFor();
	await seeLayout(page, sport);
	await page.goBack();
	await page.waitForURL(
		(url) => url.pathname === '/stats' && url.searchParams.get('member') === 'nick'
	);
	await seeLayout(page, sport);
	await page.goForward();
	await record.waitFor();
	await memberIndicator.waitFor();
	await seeLayout(page, sport);

	await scopedRequest(page, sport, '/api/head-to-head', () => navigate('/head-to-head', 'Social'));
	await memberIndicator.waitFor();
	await scopedRequest(
		page,
		sport,
		'/api/activities/heatmap/performance',
		() => navigate('/heatmap', 'Explore'),
		'nick'
	);
	await scopedRequest(page, sport, '/api/activities/heatmap/territory', () =>
		page
			.locator('select')
			.filter({ has: page.locator('option[value="density"]') })
			.selectOption('territory')
	);
	await scopedRequest(
		page,
		sport,
		'/api/segments/catalog',
		() => navigate('/segments', 'Explore'),
		'nick'
	);
	const segment = running ? 'Park running segment' : 'Canal cycling segment';
	await scopedRequest(page, sport, '/api/segments/nick-segment/leaderboard', () =>
		page.locator('main').getByRole('link', { name: segment, exact: true }).first().click()
	);
	await page.getByRole('heading', { name: segment }).waitFor();
	await page.getByRole('tab', { name: 'Leaderboard', exact: true }).click();
	await seeLayout(page, sport);
	await scopedRequest(page, sport, '/api/routes', () =>
		navigate('/explore/routes', 'Explore', null)
	);
	const routeMain = page.locator('main');
	await routeMain
		.getByText(running ? /same runner records it twice/ : /same rider records it twice/)
		.waitFor();
	await routeMain
		.getByText(running ? /frequently run routes/ : /frequently ridden routes/)
		.waitFor();
	const localRecord = running ? 'Local record' : 'Local KOM';
	await page.goto(origin + '/segment/nick-segment' + (running ? '?sport=run' : ''));
	await page.getByRole('heading', { name: localRecord, exact: true }).waitFor();
	if (running) assert.equal(await page.getByText(/Local KOM/).count(), 0);

	for (const [label, path] of [
		['Gear', '/gear'],
		['My body', '/health'],
		['Settings', '/settings']
	]) {
		await page.getByRole('button', { name: 'Profile menu', exact: true }).click();
		const link = page
			.getByRole('link', { name: label, exact: true })
			.filter({ visible: true })
			.last();
		if (path === '/gear')
			await scopedRequest(page, sport, '/cairn.v1.GearService/ListGear', () => link.click());
		else await link.click();
		await page.waitForURL((url) => url.pathname === path);
		await seeLayout(page, sport);
		if (path === '/gear')
			await page
				.locator('main')
				.getByText(running ? 'Trail shoes' : 'Touring bike', { exact: true })
				.filter({ visible: true })
				.waitFor();
	}

	// This legacy redirect intentionally removes the member, preserving sport.
	await page.goto(origin + '/athlete?member=nick' + (running ? '&sport=run' : ''));
	await page.waitForURL((url) => url.pathname === '/health' && !url.searchParams.has('member'));
	await seeLayout(page, sport);
	await navigate('/riders', 'Social', null);
	await scopedRequest(page, sport, '/api/overview', () => nickProfile.click(), 'nick');
	await memberIndicator.waitFor();
	await page.getByRole('button', { name: 'Return to my data' }).click();
	await page.getByText(workoutFor(running, false).title, { exact: true }).first().waitFor();
	await seeLayout(page, sport);
	assert.equal(await memberIndicator.count(), 0);

	await navigate('/riders', 'Social', null);
	let release;
	let complete;
	const resolved = new Promise((resolve) => (complete = resolve));
	holdMember({ release: new Promise((resolve) => (release = resolve)), complete });
	try {
		const pending = page.waitForRequest(
			(request) => new URL(request.url()).pathname === '/api/members/nick'
		);
		await nickProfile.click();
		assert.equal(requestSport(await pending), sport);
		await scopedRequest(
			page,
			sport,
			'/api/activities/feed',
			() => navigate('/activities', '', null),
			null
		);
	} finally {
		holdMember(undefined);
		release();
	}
	await resolved;
	await page.locator('main').getByText(workoutFor(running, false).title, { exact: true }).waitFor();
	assert.equal(await memberIndicator.count(), 0);
	assert.equal(await page.getByText(otherWorkout.title, { exact: true }).count(), 0);
}

async function verifyStatsYears(page, workout, sport) {
	const running = sport === 'run';
	const main = page.locator('main');
	const year = main.getByLabel('Year', { exact: true });
	const scatter = main.getByRole('region', {
		name: running ? 'Pace vs Distance' : 'Speed vs Distance'
	});
	const trends = main.getByRole('region', { name: 'Running trends' });
	const recordLink = (label) => main.getByRole('link', { name: label });
	const checkRecords = async (item) => {
		for (const name of [/Longest distance/, /Longest moving time/]) {
			const link = recordLink(name);
			await link.getByText(item.title, { exact: true }).waitFor();
			const url = new URL(await link.getAttribute('href'), origin);
			assert.equal(url.pathname, '/activities/' + item.id);
			assert.equal(url.searchParams.get('member'), 'nick');
			assert.equal(url.searchParams.get('sport'), running ? 'run' : null);
		}
	};
	await year.waitFor();
	assert.equal(await year.locator('option:checked').textContent(), 'All time');
	await checkRecords(workout);
	await scatter.getByRole('link', { name: /in 2025/ }).waitFor();
	if (running) await trends.getByRole('button', { name: 'Weekly' }).click();

	await year.selectOption('2025');
	const [older] = statsWorkouts(workout, '2025');
	await checkRecords(older);
	const totals = main.getByRole('region', { name: 'Totals for 2025' });
	await totals.getByText(running ? '2.00 km' : '16.00 km', { exact: true }).waitFor();
	const sportRow = main
		.getByRole('row')
		.filter({ has: page.getByRole('rowheader', { name: running ? 'Run' : 'Ride', exact: true }) });
	await sportRow.getByRole('cell', { name: running ? '6:45 /km' : '28.80 km/h' }).waitFor();
	assert.equal(await main.getByRole('rowheader', { name: '2026', exact: true }).count(), 0);
	await scatter.getByRole('link', { name: /in 2025/ }).waitFor();
	assert.equal(await scatter.getByRole('link').count(), 1);
	if (running) {
		assert.equal(
			await trends.getByRole('button', { name: 'Weekly' }).getAttribute('aria-pressed'),
			'true'
		);
		await trends.getByRole('rowheader', { name: 'Nov 17, 2025' }).waitFor();
		assert.equal(await trends.getByRole('rowheader').count(), 1);
	}

	await year.selectOption('2024');
	await main.getByText('No activities in 2024.', { exact: true }).waitFor();
	assert.equal(await recordLink(/Longest/).count(), 0);
	assert.equal(await trends.count(), 0);
	await scatter.getByText(running ? /^No runs/ : /^No cycling activities/).waitFor();
	assert.equal(await scatter.getByRole('link').count(), 0);

	await year.selectOption('2026');
	await checkRecords(workout);
	await main.getByRole('heading', { name: 'Totals for 2026' }).waitFor();
	await year.selectOption('all');
	await main.getByRole('heading', { name: 'Lifetime totals' }).waitFor();
	await checkRecords(workout);
	await scatter.getByRole('link', { name: /in 2025/ }).waitFor();
	assert.equal(await scatter.getByRole('link').count(), 2);
}

async function verifyLoginReturn(page, setSignedIn) {
	setSignedIn(false);
	const next = '/stats?member=nick&sport=run';
	await page.goto(origin + next);
	await page.waitForURL(
		(url) => url.pathname === '/login' && url.searchParams.get('next') === next
	);
	await page.getByRole('button', { name: 'Sign in', exact: true }).waitFor();
	await seeLayout(page, 'run');
	setSignedIn(true);
	await page.reload();
	await page.waitForURL(origin + next);
	await page.getByText('Viewing Nick', { exact: true }).filter({ visible: true }).waitFor();
	await seeLayout(page, 'run');
}

async function switchFromMenu(page, name) {
	await page.getByRole('button', { name: 'Profile menu', exact: true }).click();
	await page.getByRole('link', { name, exact: true }).click();
}

async function seeLayout(page, sport) {
	await page.locator(`html[data-sport="${sport}"]`).waitFor();
	assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true);
	assert.match(
		await page
			.locator('html')
			.evaluate((el) => getComputedStyle(el).getPropertyValue('--accent-primary').trim()),
		sport === 'run' ? /^(#10b981|#087456)$/i : /^(#2459ed|#7394ff)$/i
	);
}

async function verifyFunctionalCorrections(page, colorScheme) {
	const main = page.locator('main');
	const expectFeed = async (predicate, action) => {
		await Promise.all([
			page.waitForResponse((response) => {
				const url = new URL(response.url());
				return url.pathname === '/api/activities/feed' && predicate(url.searchParams);
			}),
			action()
		]);
	};
	await page.goto(origin + '/settings');
	const units = main.getByLabel('Cycling units');
	const setUnits = async (unit) => {
		await Promise.all([
			page.waitForResponse((response) => response.url().endsWith('/UpdateUserPreferences')),
			units.selectOption(unit)
		]);
		await main.getByText('saved', { exact: true }).waitFor();
	};
	const metricFirst = colorScheme === 'light';
	const initialUnits = metricFirst ? 'metric' : 'imperial';
	const finalUnits = metricFirst ? 'imperial' : 'metric';
	const metres = metricFirst ? '50000' : '80467.2';
	if (!metricFirst) await setUnits(initialUnits);
	await page.goto(origin + '/activities');
	await main.getByRole('button', { name: /Ranges/ }).click();
	const min = main.getByRole('spinbutton', { name: /Distance minimum/ });
	const max = main.getByRole('spinbutton', { name: /Distance maximum/ });
	await expectFeed(
		(query) => query.get('distance_min_m') === metres,
		() => min.fill('50')
	);
	await expectFeed(
		(query) => query.get('distance_max_m') === '0',
		() => max.fill('0')
	);
	await expectFeed(
		(query) => !query.has('distance_max_m'),
		() => max.fill('')
	);
	await page.goto(origin + '/settings');
	await setUnits(finalUnits);
	await expectFeed(
		(query) => query.get('distance_min_m') === metres,
		() => page.goto(origin + '/activities')
	);
	assert.ok(Math.abs(Number(await min.inputValue()) - (metricFirst ? 31.0685596 : 80.4672)) < 1e-6);
	await expectFeed(
		(query) => query.get('distance_min_m') === metres,
		() => page.reload()
	);
	await expectFeed(
		(query) => query.get('distance_min_m') === metres && query.get('sort') === 'distance_desc',
		() => main.getByLabel('Sort', { exact: true }).selectOption('distance_desc')
	);
	await expectFeed(
		(query) => !query.has('distance_min_m'),
		() => min.fill('')
	);

	// Leave Cycling set to Imperial, then change only the Run date format.
	await page.goto(origin + '/settings');
	if (finalUnits !== 'imperial') await setUnits('imperial');
	await switchFromMenu(page, 'Peloton Run');
	await page.goto(origin + '/settings?sport=run');
	assert.equal(await units.inputValue(), 'imperial');
	await main.getByText('10.50 km', { exact: true }).waitFor();
	const [preferenceResponse] = await Promise.all([
		page.waitForResponse((response) => response.url().endsWith('/UpdateUserPreferences')),
		main.getByLabel('Date format').selectOption('iso')
	]);
	assert.equal(preferenceResponse.request().postDataJSON().units, 'UNIT_SYSTEM_IMPERIAL');
	await main.getByText('saved', { exact: true }).waitFor();
	await switchFromMenu(page, 'Peloton Cycling');
	await page.goto(origin + '/settings');
	assert.equal(await units.inputValue(), 'imperial');
	assert.equal(await main.getByLabel('Date format').inputValue(), 'iso');
	await main.getByText('6.52 mi', { exact: true }).waitFor();

	await page.goto(origin + '/heatmap?sport=run');
	const from = main.getByLabel('From date (UTC)', { exact: true });
	const through = main.getByLabel('To date (inclusive, UTC)', { exact: true });
	if (!(await from.isVisible())) await main.getByRole('button', { name: 'Filters' }).click();
	await from.fill('2026-12-31');
	await Promise.all([
		page.waitForResponse((response) => {
			const url = new URL(response.url());
			return (
				url.pathname === '/api/activities/heatmap/performance' &&
				url.searchParams.get('from') === '2026-12-31' &&
				url.searchParams.get('to') === '2027-01-01'
			);
		}),
		through.fill('2026-12-31')
	]);
	await expectFeed(
		(query) => query.get('from') === '2026-12-31' && query.get('to') === '2027-01-01',
		() => main.getByRole('link', { name: 'View matching activities' }).click()
	);
	assert.equal(await through.inputValue(), '2026-12-31');

	for (const [initial, chosen] of [
		['ride', 'run'],
		['run', 'ride']
	]) {
		await page.goto(origin + '/activities/new?sport=' + initial);
		const sport = main.locator('#type');
		const gear = main.locator('#gear');
		await gear.locator('option[value="' + initial + '-gear"]').waitFor({ state: 'attached' });
		await gear.selectOption(initial + '-gear');
		await sport.selectOption(chosen);
		assert.equal(await gear.inputValue(), '');
		assert.equal(await gear.locator('option[value="' + initial + '-gear"]').count(), 0);
		await gear.selectOption(chosen + '-gear');
		await main.locator('#start-date').fill('2026-01-02');
		await main.locator('#start-clock').fill('10:00');
		await main.locator('#dur').fill('30');
		const [create] = await Promise.all([
			page.waitForResponse(
				(response) => new URL(response.url()).pathname === '/api/activities/manual'
			),
			main.getByRole('button', { name: 'Create activity' }).click()
		]);
		assert.equal(create.request().postDataJSON().gear_id, chosen + '-gear');
		assert.equal(create.request().postDataJSON().type, chosen);
		await page.waitForURL(
			(url) => url.pathname === '/activities/' + (chosen === 'run' ? 'forest-run' : 'canal-ride')
		);

		const id = initial === 'ride' ? 'canal-ride' : 'forest-run';
		await page.goto(origin + '/activities/' + id + '/edit?sport=' + initial);
		assert.equal(await gear.inputValue(), initial + '-gear');
		await sport.selectOption(chosen);
		assert.equal(await gear.inputValue(), '');
		await gear.selectOption(chosen + '-gear');
		const [update] = await Promise.all([
			page.waitForResponse((response) => response.url().endsWith('/UpdateActivity')),
			main.getByRole('button', { name: 'Save', exact: true }).click()
		]);
		assert.equal(update.request().postDataJSON().gearId, chosen + '-gear');
		assert.equal(update.request().postDataJSON().type, 'ACTIVITY_TYPE_' + chosen.toUpperCase());
		await page.waitForURL((url) => url.pathname === '/activities/' + id);
	}

	await page.goto(origin + '/review?sport=ride');
	const second = main.getByRole('listitem').filter({ hasText: 'Second recording' });
	const third = main.getByRole('listitem').filter({ hasText: 'Third recording' });
	const duplicate = (id) => third.locator('a[href^="/activities/' + id + '"]');
	await duplicate('second').waitFor();
	await second
		.getByText(colorScheme === 'light' ? '2026-01-01' : '2025-12-31', { exact: true })
		.waitFor();
	await second.getByRole('button', { name: 'Merge', exact: true }).click();
	await duplicate('first').waitFor();
	assert.equal(await duplicate('second').count(), 0);
	assert.equal(await second.count(), 0);
	await page.goto(origin + '/gear?sport=ride');
	await main
		.getByText(/2026-01-01/)
		.first()
		.waitFor();
}
