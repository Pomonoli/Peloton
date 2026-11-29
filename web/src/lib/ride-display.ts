import { formatPace, intlLocale } from '#lib/format.js';
import { m } from '#lib/paraglide/messages.js';
import type { RideMetric } from '#lib/ride-track.js';

const metricLabels: Record<RideMetric, () => string> = {
	speedKmh: m.ride_speed,
	eleM: m.ride_elevation,
	gradient: m.ride_gradient,
	hr: m.detail_label_heart_rate,
	power: m.ride_power
};

export function metricLabel(metric: RideMetric, running: boolean): string {
	return metric === 'speedKmh' && running ? m.sport_pace() : metricLabels[metric]();
}

export function metricValue(metric: RideMetric, value: number, running = false): string {
	if (metric === 'speedKmh' && running) return formatPace(value / 3.6);
	const units = { speedKmh: 'km/h', eleM: 'm', gradient: '%', hr: 'bpm', power: 'W' };
	const digits = metric === 'speedKmh' || metric === 'gradient' ? 1 : 0;
	return `${new Intl.NumberFormat(intlLocale(), { maximumFractionDigits: digits }).format(value)} ${units[metric]}`;
}
