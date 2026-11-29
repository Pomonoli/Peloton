// Peloton needs a server. Let the browser handle all subresources and API
// traffic normally. Only replace failed app document navigations with a
// built-in public message. Nothing goes into Cache Storage.
const unavailable = `<!doctype html>
<html lang="en">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">
<meta name="color-scheme" content="light dark">
<title>Connection unavailable · Peloton</title>
<style>
	body { font: 1rem/1.5 system-ui, sans-serif; max-width: 32rem; margin: 12vh auto; padding: 0 1rem; }
</style>
<h1>Peloton can’t connect</h1>
<p>Check your internet connection. If it’s working, Peloton may be temporarily unavailable.</p>
<p><a href="">Try again</a></p>
</html>`;

self.addEventListener('install', (event) => {
	event.waitUntil(self.skipWaiting());
});

self.addEventListener('activate', (event) => {
	event.waitUntil(self.clients.claim());
});

self.addEventListener('fetch', (event) => {
	const request = event.request;
	if (request.mode !== 'navigate' || request.method !== 'GET') return;

	const url = new URL(request.url);
	if (url.origin !== self.location.origin) return;
	if (/^\/(?:api|auth|oauth|webhooks|content|mcp)(?:\/|$)/.test(url.pathname)) return;
	if (/^\/(?:healthz|readyz|metrics)$/.test(url.pathname) || url.pathname.includes('.')) return;

	event.respondWith(
		fetch(request)
			.then((response) => {
				if (response.status < 502 || response.status > 504) return response;
				return offlineResponse();
			})
			.catch(offlineResponse)
	);
});

function offlineResponse() {
	return new Response(unavailable, {
		status: 503,
		headers: {
			'Content-Type': 'text/html; charset=utf-8',
			'Cache-Control': 'no-store'
		}
	});
}
