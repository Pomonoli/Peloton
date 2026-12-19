<script lang="ts">
	import { onMount } from 'svelte';
	import { m } from '#lib/paraglide/messages.js';
	let clients: string[] = [];
	let connected = $state<boolean | null>(null);
	let busy = $state(false);
	let failed = $state(false);

	async function refresh(revoke = false) {
		if (busy) return;
		if (revoke && !confirm(m.chatgpt_confirm())) return;
		busy = true;
		failed = false;
		try {
			if (revoke)
				for (const client of clients) {
					const res = await fetch('/api/oauth/apps/' + encodeURIComponent(client), {
						method: 'DELETE'
					});
					if (!res.ok) throw new Error();
				}
			const res = await fetch('/api/oauth/apps', { cache: 'no-store' });
			if (!res.ok) throw new Error();
			const data = await res.json();
			clients = data.apps
				.filter((a: { chatgpt: boolean }) => a.chatgpt)
				.map((a: { client_id: string }) => a.client_id);
			connected = clients.length > 0;
		} catch {
			failed = true;
			connected = null;
		} finally {
			busy = false;
		}
	}
	onMount(() => {
		void refresh();
	});
</script>

<svelte:window onfocus={() => refresh()} />
<section id="chatgpt" class="surface space-y-3 p-5">
	<div class="flex flex-wrap items-center justify-between gap-2">
		<h2 class="flex items-center gap-2 text-base font-medium">
			<img src="/chatgpt.svg" class="size-8 rounded-lg bg-zinc-900 p-1" alt="" />ChatGPT
		</h2>
		<p role="status" class="text-sm text-zinc-400">
			{failed
				? m.chatgpt_error()
				: connected === null
					? m.chatgpt_check()
					: connected
						? m.chatgpt_active()
						: m.chatgpt_inactive()}
		</p>
	</div>
	<p class="text-sm text-zinc-400">{m.chatgpt_consent()}</p>
	{#if connected === false}<p class="text-sm text-zinc-400">{m.chatgpt_install()}</p>{/if}
	<div class="flex flex-wrap items-center gap-3 text-sm">
		{#if connected}
			<button class="action" disabled={busy} onclick={() => refresh(true)}
				>{m.chatgpt_revoke()}</button
			>
		{:else if connected === false}
			<a
				class="action action-primary"
				href="https://chatgpt.com/plugins"
				rel="noopener noreferrer"
				target="_blank">{m.chatgpt_connect()}</a
			>
		{/if}
		<button class="action" disabled={busy} onclick={() => refresh()}>{m.chatgpt_refresh()}</button>
		<a href="/chatgpt.html#privacy" target="_blank" rel="noopener noreferrer" class="underline"
			>{m.chatgpt_privacy()}</a
		>
	</div>
</section>
