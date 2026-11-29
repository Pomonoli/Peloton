<script lang="ts">
	import { m } from '#lib/paraglide/messages.js';
	import { sportHref } from '#lib/sport.js';
</script>

<svelte:head><title>{m.sport_run_planner_title()}</title></svelte:head>

<section class="space-y-4">
	<h1 class="page-title">{m.sport_run_planner_title()}</h1>
	<div class="surface space-y-4 p-4">
		<p class="text-zinc-300">{m.sport_run_planner_message()}</p>
		<a class="action action-primary inline-flex" href={sportHref('/explore/routes', 'run')}>
			{m.routes_title()}
		</a>
	</div>
</section>
