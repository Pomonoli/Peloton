// Shared, reactive user display preferences. Seeded from the logged-in user
// (in the root layout) and updated immediately on change, so every formatter
// that reads it re-renders site-wide. Mirrors the server-side, Connect-exposed
// User preferences (units + date format).

export type DateFmt = '' | 'iso' | 'us' | 'eu';
export type Units = 'metric' | 'imperial';

const account = $state<{ dateFormat: DateFmt; units: Units; running: boolean }>({
	dateFormat: '',
	units: 'metric',
	running: false
});

export const prefs = {
	get dateFormat() {
		return account.dateFormat;
	},
	get units(): Units {
		return account.running ? 'metric' : account.units;
	}
};

export function setPrefs(p: { dateFormat?: string; units?: string; running?: boolean }) {
	if (p.dateFormat !== undefined) account.dateFormat = (p.dateFormat || '') as DateFmt;
	if (p.units !== undefined) account.units = p.units === 'imperial' ? 'imperial' : 'metric';
	if (p.running !== undefined) account.running = p.running;
}
