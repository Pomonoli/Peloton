// Run against the disposable embedded Go application started by check-release-image.sh.
import assert from 'node:assert/strict';
import { randomBytes } from 'node:crypto';
import { chromium, devices } from 'playwright-core';

const origin = process.env.PELOTON_TEST_ORIGIN;
const version = process.env.PELOTON_TEST_VERSION;
const commit = process.env.PELOTON_TEST_COMMIT;
const settingsPath = '/settings?from=deep-link';
const settingsURL = origin + settingsPath;
const immutable = '/_app/immutable/';
const mobile = await chromium.launchPersistentContext('', {
	...devices['Pixel 7'],
	channel: 'chromium',
	executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE,
	colorScheme: 'dark'
});

try {
	const page = mobile.pages()[0];
	await page.goto(settingsURL);
	await page.getByLabel('Username or email').fill('admin@peloton.test');
	await page.getByLabel('Password', { exact: true }).fill(process.env.PELOTON_TEST_PASSWORD);
	await page.getByRole('button', { name: 'Sign in', exact: true }).click();
	await page.getByRole('heading', { name: 'Choose a new password' }).waitFor();
	const newPassword = randomBytes(24).toString('hex');
	await page.getByLabel('New password', { exact: true }).fill(newPassword);
	await page.getByLabel('Repeat new password').fill(newPassword);
	await page.getByRole('button', { name: 'Set password and continue' }).click();
	await page.waitForURL(settingsURL);
	const versionText = page.getByText(`Peloton ${version}`, { exact: true });
	await versionText.waitFor();
	await page.getByText(`Source commit ${commit}`).waitFor();

	const cdp = await mobile.newCDPSession(page);
	assert.equal(await page.locator('html').getAttribute('data-theme'), 'dark');
	assert.equal(await page.locator('meta[name="theme-color"]').getAttribute('content'), '#131e31');
	assert.equal(
		await page.locator('meta[name="viewport"]').getAttribute('content'),
		'width=device-width, initial-scale=1, viewport-fit=cover'
	);
	assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true);
	await page.locator('nav[aria-label="Main navigation"]').last().waitFor();

	const manifestResponse = await mobile.request.get(origin + '/manifest.webmanifest');
	assert.equal(manifestResponse.headers()['content-type'], 'application/manifest+json');
	assert.match(manifestResponse.headers()['cache-control'], /no-cache/);
	const manifest = await manifestResponse.json();
	assert.deepEqual(
		[
			manifest.name,
			manifest.short_name,
			manifest.id,
			manifest.start_url,
			manifest.scope,
			manifest.display
		],
		['Peloton', 'Peloton', '/', '/', '/', 'standalone']
	);
	for (const [path, size] of [
		['/favicon-192x192.png', 192],
		['/favicon-512x512.png', 512],
		['/peloton-maskable.png', 512],
		['/apple-touch-icon.png', 180]
	]) {
		const response = await mobile.request.get(origin + path);
		assert.ok(response.ok(), path);
		assert.match(response.headers()['content-type'], /^image\/png/);
		const png = await response.body();
		assert.equal(png.readUInt32BE(16), size, path);
		assert.equal(png.readUInt32BE(20), size, path);
		if (path === '/peloton-maskable.png') {
			assert.equal(png[25], 2, 'maskable icon uses opaque RGB');
			assert.ok(manifest.icons.some((icon) => icon.src === path && icon.purpose === 'maskable'));
		}
	}
	await page.waitForFunction(() => navigator.serviceWorker.controller?.state === 'activated');
	assert.deepEqual((await cdp.send('Page.getInstallabilityErrors')).installabilityErrors, []);
	await cdp.send('PWA.install', { manifestId: origin + '/', installUrlOrBundleUrl: origin + '/' });
	const appOpened = mobile.waitForEvent('page');
	await cdp.send('PWA.launch', { manifestId: origin + '/' });
	const appPage = await appOpened;
	await appPage.waitForURL(origin + '/');
	await appPage.locator('h1.home-title').waitFor();
	await appPage.close();

	await page.getByRole('button', { name: 'Profile menu', exact: true }).click();
	await page.getByRole('link', { name: 'Peloton Run', exact: true }).click();
	await page.waitForURL(origin + '/?sport=run');
	const runningOpened = mobile.waitForEvent('page');
	await cdp.send('PWA.launch', { manifestId: origin + '/' });
	const runningApp = await runningOpened;
	await runningApp.waitForURL(origin + '/?sport=run');
	await runningApp.locator('html[data-sport="run"]').waitFor();
	await runningApp.close();
	await page.getByRole('button', { name: 'Profile menu', exact: true }).click();
	await page.getByRole('link', { name: 'Peloton Cycling', exact: true }).click();
	await page.waitForURL(origin + '/');
	await page.goto(settingsURL);
	await versionText.waitFor();

	const shell = await mobile.request.get(settingsURL);
	assert.match(shell.headers()['cache-control'], /no-cache/);
	const asset = (await shell.text()).match(/\/_app\/immutable\/entry\/start\.[\w-]+\.js/)?.[0];
	assert.ok(asset, 'the production shell has a fingerprinted bootstrap');
	assert.match((await mobile.request.get(origin + asset)).headers()['cache-control'], /immutable/);
	const missing = await mobile.request.get(origin + immutable + 'retired.js');
	assert.equal(missing.status(), 404);
	assert.equal(missing.headers()['cache-control'], 'no-store');
	const build = await mobile.request.get(origin + '/api/version');
	assert.match(build.headers()['cache-control'], /no-store/);
	assert.deepEqual((({ version, commit }) => ({ version, commit }))(await build.json()), {
		version,
		commit
	});

	const oldTab = await mobile.browser().newContext({
		storageState: await mobile.storageState(),
		serviceWorkers: 'block'
	});
	try {
		await checkStaleAsset(oldTab);
		await checkBackendFailure(oldTab);
	} finally {
		await oldTab.close();
	}

	await mobile.setOffline(true);
	await page.getByRole('status').filter({ hasText: 'You’re offline' }).waitFor();
	const offline = await page.reload({ waitUntil: 'domcontentloaded' });
	assert.equal(offline.status(), 503);
	await page.getByRole('heading', { name: 'Peloton can’t connect' }).waitFor();
	assert.deepEqual(await page.evaluate(() => caches.keys()), []);
	await mobile.setOffline(false);
	await page.getByRole('link', { name: 'Try again' }).click();
	await page.waitForURL(settingsURL);
	await versionText.waitFor();
	assert.deepEqual(await page.evaluate(() => caches.keys()), []);

	await page
		.locator('form[action="/auth/logout"] button')
		.last()
		.evaluate((button) => button.form.requestSubmit());
	await page.waitForURL((url) => url.pathname === '/login');
	await page.goto(settingsURL);
	await page.waitForURL((url) => url.pathname === '/login');
	await page.getByRole('button', { name: 'Sign in', exact: true }).waitFor();
	assert.equal(await versionText.count(), 0);
	assert.deepEqual(await page.evaluate(() => caches.keys()), []);
	console.log(
		'Production PWA manifest, installability, mobile layout, updates, privacy and recovery passed.'
	);
} finally {
	await mobile.close();
}

async function checkStaleAsset(context) {
	const page = await context.newPage();
	await page.goto(settingsURL);
	await page.getByText(`Peloton ${version}`, { exact: true }).waitFor();
	let retired = false;
	let versionRead = false;
	await page.route('**/_app/immutable/nodes/*.js', (route) => {
		if (retired) return route.continue();
		retired = true;
		return route.fulfill({ status: 404, body: 'old route chunk removed' });
	});
	await page.route('**/_app/version.json', (route) => {
		versionRead = true;
		return route.fulfill({ json: { version: 'new-deployment' } });
	});
	// Avoid preloading the destination before navigation attempts to import it.
	await page.evaluate(() => {
		const link = document.createElement('a');
		link.href = '/connections';
		link.dataset.sveltekitPreloadData = 'off';
		link.textContent = 'Open connections for update test';
		document.body.prepend(link);
	});
	const newDocument = page.waitForResponse(
		(result) => result.request().isNavigationRequest() && result.url() === origin + '/connections'
	);
	await page.getByRole('link', { name: 'Open connections for update test' }).click();
	assert.equal((await newDocument).status(), 200);
	assert.ok(retired && versionRead);
	await page.getByRole('heading', { name: 'Connections', exact: true }).first().waitFor();
	await page.close();
}

async function checkBackendFailure(context) {
	const page = await context.newPage();
	await page.route('**/cairn.v1.AuthService/GetCurrentUser', (route) => route.abort('failed'));
	await page.goto(settingsURL);
	await page
		.getByText('Peloton can’t connect. Check your internet connection and try again.')
		.waitFor();
	assert.equal(page.url(), settingsURL);
	await page.unroute('**/cairn.v1.AuthService/GetCurrentUser');
	await page.getByRole('link', { name: 'Try again' }).click();
	await page.getByText(`Peloton ${version}`, { exact: true }).waitFor();
	await page.close();
}
