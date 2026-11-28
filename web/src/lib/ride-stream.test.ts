import { create } from '@bufbuild/protobuf';
import { describe, expect, it } from 'vitest';
import { ActivityStreamSchema, StreamChannel } from '#lib/proto/cairn/v1/activity_pb.js';
import { alignTrackSensors, streamToView } from './ride-stream';

describe('activity stream sensor presence', () => {
	it('keeps coasting and missing observations distinct in charts and GPS points', () => {
		const stream = create(ActivityStreamSchema, {
			sampleCount: 5,
			timeS: [0, 1, 2, 3, 4],
			latitude: [51, 51, 51, Number.NaN, 51],
			longitude: [4, 4.001, 4.002, 4.003, 4.004],
			heartRateBpm: [120, 0, 122, 0, 130],
			powerW: [200, 0, 0, 0, 220],
			cadence: [80, 0, 0, 0, 90],
			sensorPresence: Uint8Array.from([7, 6, 1, 0]),
			distanceM: [0, 70, 140, Number.NaN, 280],
			altitudeM: [0, 8, Number.NaN, Number.NaN, Number.POSITIVE_INFINITY],
			speedMps: [0, 7, 7, Number.NaN, 8],
			channels: [
				StreamChannel.LATITUDE,
				StreamChannel.LONGITUDE,
				StreamChannel.HEART_RATE,
				StreamChannel.POWER,
				StreamChannel.CADENCE,
				StreamChannel.DISTANCE,
				StreamChannel.ALTITUDE,
				StreamChannel.SPEED
			]
		});
		const view = streamToView(stream)!;
		expect(view.hr).toEqual([120, null, 122, null, null]);
		expect(view.power).toEqual([200, 0, null, null, null]);
		expect(view.cadence).toEqual([80, 0, null, null, null]);
		expect(view.track.map((p) => p.power)).toEqual([200, 0, null, null]);
		expect(view.track.at(-1)?.eleM).toBeNull();
		expect(view.track[0]?.speedKmh).toBe(0);
		expect(alignTrackSensors(view.track, [0, 1, 2], 0, null, [100, 120, 140])[1]?.power).toBe(0);
		expect(alignTrackSensors(view.track, [10], 0, [90], null)).toEqual(view.track);
		expect(alignTrackSensors(view.track, [], 0, null, null)).toBe(view.track);
	});

	it('reads legacy columns and absent streams', () => {
		expect(streamToView(undefined)).toBeNull();
		const view = streamToView(
			create(ActivityStreamSchema, {
				sampleCount: 2,
				timeS: [0, 1],
				powerW: [0, 200],
				channels: [StreamChannel.POWER]
			})
		);
		expect(view?.power).toEqual([null, 200]);
		expect(view?.cadence).toBeNull();
		expect(view?.coordinates).toEqual([]);
	});
});
