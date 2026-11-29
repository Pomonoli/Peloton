<script lang="ts">
	import { sportHref } from '#lib/sport.js';
	import { page } from '$app/state';
	import { APP_NAME } from '$app/env/public';
	import { m } from '#lib/paraglide/messages.js';
	import { signInURL } from '#lib/auth-navigation.js';

	const status = $derived(page.status);
	const title = $derived(
		status === 401
			? m.login_required_title()
			: status === 403
				? m.page_forbidden_title()
				: status === 404
					? m.page_missing_title()
					: m.page_unavailable_title()
	);
	const detail = $derived(
		status === 403
			? m.page_forbidden_body()
			: status === 404
				? page.error?.message
					? page.error.message === 'Not Found'
						? m.page_missing_body()
						: page.error.message
					: m.page_missing_body()
				: page.error?.message === 'Internal Error'
					? null
					: page.error?.message
	);
</script>

<svelte:head><title>{title} · {APP_NAME}</title></svelte:head>

<section class="mx-auto max-w-lg space-y-3 surface p-4 sm:p-6">
	<h1 class="page-title">{title}</h1>
	{#if detail}
		<p class="text-sm wrap-anywhere text-quiet">{detail}</p>
	{:else if status >= 500}
		<p class="text-sm text-quiet">{m.page_unavailable_body()}</p>
	{/if}
	<div class="flex flex-wrap gap-2">
		{#if status === 401}
			<a href={signInURL(page.url)} class="action action-primary" data-sveltekit-reload>
				{m.menu_signin()}
			</a>
		{:else if status >= 500}
			<button class="action action-primary" type="button" onclick={() => location.reload()}>
				{m.page_reload()}
			</button>
		{/if}
		<a href={sportHref('/')} class="action">{m.app_nav_return_home()}</a>
	</div>
</section>
