<script lang="ts">
	import { onMount } from 'svelte';
	import { formatDate } from '#lib/format.js';
	import { m } from '#lib/paraglide/messages.js';

	type Invite = {
		id: string;
		prefix: string;
		email: string;
		role: string;
		status: string;
		created_at: string;
		expires_at: string | null;
		used_at: string | null;
	};

	let invites = $state<Invite[]>([]);
	let role = $state('user');
	let email = $state('');
	let expiresDays = $state(30);
	let creating = $state(false);
	let revoking = $state(false);
	let loadState = $state<'loading' | 'ready' | 'failed'>('loading');
	let error = $state<string | null>(null);
	let copyStatus = $state('');
	let newInvite = $state<{ code: string; signup_url: string } | null>(null);

	async function load() {
		loadState = 'loading';
		try {
			const res = await fetch('/api/admin/invites');
			if (!res.ok) throw new Error();
			invites = (await res.json()).invites ?? [];
			loadState = 'ready';
		} catch {
			loadState = 'failed';
		}
	}
	onMount(load);

	async function create() {
		if (creating || revoking) return;
		creating = true;
		error = null;
		copyStatus = '';
		newInvite = null;
		try {
			const res = await fetch('/api/admin/invites', {
				method: 'POST',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify({ role, email: email.trim(), expires_in_days: expiresDays })
			});
			if (!res.ok) throw new Error();
			const body = await res.json();
			newInvite = { code: body.code, signup_url: body.signup_url };
			email = '';
			await load();
		} catch {
			error = m.admin_invite_create_failed();
		} finally {
			creating = false;
		}
	}

	async function revoke(id: string) {
		if (creating || revoking) return;
		revoking = true;
		error = null;
		try {
			const res = await fetch(`/api/admin/invites/${id}/revoke`, { method: 'POST' });
			if (!res.ok) throw new Error();
			await load();
		} catch {
			error = m.admin_invite_revoke_failed();
		} finally {
			revoking = false;
		}
	}

	async function copyInvite(url: string) {
		try {
			await navigator.clipboard.writeText(url);
			copyStatus = m.admin_invite_copied();
		} catch {
			copyStatus = m.admin_invite_copy_failed();
		}
	}

	const statusColor: Record<string, string> = {
		active: 'bg-emerald-500/15 text-emerald-300',
		used: 'bg-zinc-700 text-zinc-300',
		expired: 'bg-amber-500/15 text-amber-300',
		revoked: 'bg-red-500/15 text-red-300'
	};
</script>

<section class="surface">
	<header class="border-b border-zinc-800 px-5 py-3">
		<h2 class="section-title">Invites</h2>
		<p class="mt-1 text-xs text-zinc-500">
			Mint a single-use code so someone can self-register. The code is shown once — share the signup
			link with the invitee.
		</p>
	</header>

	<div class="space-y-4 p-5">
		<!-- Create -->
		<form
			class="flex flex-wrap items-end gap-3"
			onsubmit={(event) => {
				event.preventDefault();
				void create();
			}}
		>
			<div>
				<label for="inv-role" class="mb-1 block text-xs text-zinc-500">Role</label>
				<select id="inv-role" bind:value={role} class="field">
					<option value="user">user</option>
					<option value="admin">admin</option>
				</select>
			</div>
			<div>
				<label for="inv-expires" class="mb-1 block text-xs text-zinc-500">Expires in (days)</label>
				<input
					id="inv-expires"
					type="number"
					min="1"
					required
					bind:value={expiresDays}
					class="field w-24"
				/>
			</div>
			<div class="min-w-32 flex-1">
				<label for="inv-email" class="mb-1 block text-xs text-zinc-500">Pin email (optional)</label>
				<input
					id="inv-email"
					type="email"
					bind:value={email}
					placeholder="alice@example.com"
					class="field w-full"
				/>
			</div>
			<button type="submit" disabled={creating || revoking} class="action action-primary">
				{creating ? 'Creating…' : 'Create invite'}
			</button>
		</form>

		{#if error}
			<div
				role="alert"
				class="rounded border border-red-700/50 bg-red-950/30 px-3 py-2 text-xs text-red-300"
			>
				{error}
			</div>
		{/if}

		{#if newInvite}
			<div
				class="rounded border border-amber-700/50 bg-amber-950/30 px-3 py-2 text-xs text-amber-200"
			>
				<div class="font-medium">
					Invite created — copy the link now, the code won't be shown again:
				</div>
				<code class="mt-1 block break-all rounded bg-zinc-950/60 px-2 py-1 font-mono text-amber-100"
					>{newInvite.signup_url}</code
				>
				<button type="button" onclick={() => copyInvite(newInvite!.signup_url)} class="action mt-2"
					>Copy link</button
				>
				{#if copyStatus}<p role="status" class="mt-1">{copyStatus}</p>{/if}
			</div>
		{/if}

		<!-- List -->
		{#if loadState === 'failed'}
			<div class="flex flex-wrap items-center justify-between gap-2 text-sm text-quiet">
				<p role="alert">{m.admin_invites_load_failed()}</p>
				<button type="button" class="action" onclick={load}>{m.community_retry()}</button>
			</div>
		{:else if loadState === 'loading'}
			<p role="status" class="text-sm text-quiet">{m.ride_loading()}</p>
		{:else if invites.length > 0}
			<ul class="divide-y divide-zinc-800 rounded border border-zinc-800">
				{#each invites as i (i.id)}
					<li
						class="flex flex-wrap items-center justify-between gap-2 px-3 py-2 text-xs wrap-anywhere"
					>
						<div>
							<span class="font-mono text-zinc-300">{i.prefix}</span>
							<span
								class="ml-2 rounded px-1.5 py-0.5 {statusColor[i.status] ??
									'bg-zinc-800 text-zinc-400'}">{i.status}</span
							>
							<span class="ml-2 rounded bg-zinc-800 px-1.5 py-0.5 text-zinc-400">{i.role}</span>
							{#if i.email}<span class="ml-2 text-zinc-500">{i.email}</span>{/if}
							<div class="mt-0.5 text-quiet">
								created {formatDate(i.created_at)}{#if i.expires_at}
									· expires {formatDate(i.expires_at)}{/if}
							</div>
						</div>
						{#if i.status === 'active'}
							<button
								type="button"
								disabled={revoking || creating}
								onclick={() => revoke(i.id)}
								class="action hover:text-red-300"
							>
								Revoke
							</button>
						{/if}
					</li>
				{/each}
			</ul>
		{:else}
			<p class="text-sm text-quiet">{m.admin_invites_empty()}</p>
		{/if}
	</div>
</section>
