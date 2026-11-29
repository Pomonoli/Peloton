import { m } from '#lib/paraglide/messages.js';
import type { ActivityStreamView } from './+layout';

export interface ChartSeries {
	label: string;
	values: (number | null)[];
	color: string;
	unit?: string;
	fill?: boolean;
}

// Build the StreamChart series for an activity — only includes channels that
// actually carry data. Shared by the activity detail page and the full-screen
// streams subpage so both render identical series.
export function buildSeries(stream: ActivityStreamView | null, running = false): ChartSeries[] {
	if (!stream) return [];
	const xs: ChartSeries[] = [];
	if (stream.hr) {
		xs.push({
			label: m.detail_label_heart_rate(),
			values: stream.hr,
			color: 'var(--plot-heart-rate)',
			unit: 'bpm'
		});
	}
	if (stream.power) {
		xs.push({ label: 'Power', values: stream.power, color: 'var(--plot-power)', unit: 'W' });
	}
	if (stream.cadence) {
		xs.push({
			label: 'Cadence',
			values: stream.cadence,
			color: 'var(--plot-cadence)',
			unit: running ? m.sport_cadence_unit() : 'rpm'
		});
	}
	if (stream.speed) {
		// m/s → km/h for a readable axis.
		xs.push({
			label: running ? m.sport_pace() : 'Speed',
			values: stream.speed.map((v) => {
				if (v == null) return null;
				if (running) return v > 0 && Number.isFinite(v) ? 1000 / 60 / v : null;
				return Math.round(v * 3.6 * 10) / 10;
			}),
			color: 'var(--plot-speed)',
			unit: running ? 'min/km' : 'km/h'
		});
	}
	if (stream.altitude) {
		xs.push({
			label: 'Elevation',
			values: stream.altitude,
			color: 'var(--plot-elevation)',
			unit: 'm',
			fill: true
		});
	}
	return xs.filter((series) =>
		series.values.some((value) => value != null && Number.isFinite(value))
	);
}
