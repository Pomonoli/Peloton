// Icons are single multi-subpath `d` strings (24×24, stroked).
export const icons = {
	running:
		'M16.5 5a1.5 1.5 0 1 0 0-3 1.5 1.5 0 0 0 0 3z M5 9l4-3 4 1 3 4h4 M13 7l-3 6 5 3-2 5 M10 13l-4 5H2',
	overview: 'M3 11.5 12 4l9 7.5 M5 10v10h5v-6h4v6h5V10',
	activities: 'M8 6h13 M8 12h13 M8 18h13 M3.5 6h.01 M3.5 12h.01 M3.5 18h.01',
	routes:
		'M6 17a2 2 0 1 0 0 4 2 2 0 0 0 0-4z M18 3a2 2 0 1 0 0 4 2 2 0 0 0 0-4z M8 19h7a4 4 0 0 0 0-8H9a3 3 0 0 1 0-6h7',
	planner: 'M4 4h6l4 16h6 M4 20h6l4-16h6 M4 4v16 M20 4v16',
	heatmap:
		'M12 22c4.4 0 7-2.9 7-6.5 0-3-1.7-5-3.5-7-.5 2-1.5 3-2.5 3.5.5-3-1-6.5-4-9 .3 3-1 4.5-2.5 6.5C5 11.5 5 13.7 5 15.5 5 19.1 7.6 22 12 22z',
	compass: 'M22 12a10 10 0 1 1-20 0 10 10 0 0 1 20 0z M15.8 8.2l-2.3 5.3-5.3 2.3 2.3-5.3z',
	analysis: 'M3 3v18h18 M7 14l4-4 3 3 5-6',
	stats: 'M6 20v-8 M12 20V6 M18 20v-5',
	records:
		'M8 21h8 M12 17v4 M7 4h10v5a5 5 0 0 1-10 0z M7 6H4.5a2.5 2.5 0 0 0 2.6 4 M17 6h2.5a2.5 2.5 0 0 1-2.6 4',
	segments: 'm8 3 4 8 5-5 5 15H2L8 3',
	crown: 'm2 6 5 4 5-6 5 6 5-4-3 12H5z M5 21h14',
	repeat: 'm17 2 4 4-4 4 M3 11V9a3 3 0 0 1 3-3h15 M7 22l-4-4 4-4 M21 13v2a3 3 0 0 1-3 3H3',

	health:
		'M19.5 12.6 12 20l-7.5-7.4A5 5 0 1 1 12 6.3a5 5 0 1 1 7.5 6.3 M6.7 12h1.5l1.3-2 2.5 4.5 1.3-2h2',
	connections:
		'M10 13a5 5 0 0 0 7.5.5l3-3a5 5 0 0 0-7.1-7.1L12 4.8 M14 11a5 5 0 0 0-7.5-.5l-3 3a5 5 0 0 0 7.1 7.1L12 19.2',
	gear: 'M5.5 17.5a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7z M18.5 17.5a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7z M5.5 14l3-7h7l3 7 M8.5 7l1.5 3h6 M12 14V7',
	review:
		'M22 12h-6l-2 3h-4l-2-3H2 M5.4 5.1 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.4-6.9A2 2 0 0 0 16.8 4H7.2a2 2 0 0 0-1.8 1.1z',
	settings: 'M4 21v-7 M4 10V3 M12 21v-9 M12 8V3 M20 21v-5 M20 12V3 M2 14h4 M10 8h4 M18 16h4',
	admin: 'M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z',
	moderation: 'M4 15s1-1 4-1 5 2 8 2 4-1 4-1V3s-1 1-4 1-5-2-8-2-4 1-4 1z M4 22v-7',
	friends:
		'M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2 M13 7a4 4 0 1 1-8 0 4 4 0 0 1 8 0 M22 21v-2a4 4 0 0 0-3-4 M16 3.2a4 4 0 0 1 0 7.6',
	logout: 'M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4 M16 17l5-5-5-5 M21 12H9',
	clock: 'M12 7v5l3 2 M22 12a10 10 0 1 1-20 0 10 10 0 0 1 20 0z',
	speed: 'M4.5 18a9 9 0 1 1 15 0 M12 14l4-4 M7.5 11h.01 M12 7.5h.01',
	chevron: 'm9 6 6 6-6 6',
	back: 'm14 6-6 6 6 6',
	swap: 'M3 8h17l-4-4 M21 16H4l4 4',
	upload: 'M12 16V3m-4 4 4-4 4 4 M4 15v5h16v-5',
	search: 'M16 16l5 5 M18 10a8 8 0 1 1-16 0 8 8 0 0 1 16 0z',
	filter: 'M4 7h16 M7 12h10 M10 17h4',
	download: 'M12 3v12m-4-4 4 4 4-4 M4 16v4h16v-4',
	ascend: 'M3 18 18 6 M10 6h8v8',
	descend: 'M3 6l15 12 M10 18h8v-8',
	plus: 'M12 5v14 M5 12h14',
	minus: 'M5 12h14',
	fit: 'M8 4H4v4 M16 4h4v4 M20 16v4h-4 M4 16v4h4 M12 8v8 M8 12h8',
	expand: 'M8 4H4v4 M16 4h4v4 M20 16v4h-4 M4 16v4h4',
	shrink: 'M4 8h4V4 M20 8h-4V4 M16 20v-4h4 M8 20v-4H4',
	layers: 'm12 3 9 5-9 5-9-5z M3 12l9 5 9-5 M3 16l9 5 9-5',
	share: 'M12 14V3m-4 4 4-4 4 4 M6 12H4v8h16v-8h-2',
	reset: 'M4 10a8 8 0 1 1 1.5 7 M4 4v6h6',
	flag: 'M5 21V4 M5 4c5-4 9 4 14 0v10c-5 4-9-4-14 0'
} as const;

export type IconName = keyof typeof icons;
