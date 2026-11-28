package fileimport

import (
	"bytes"
	"encoding/binary"
	"testing"
	"time"

	"github.com/tormoder/fit"
)

func TestParseFITTimer(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		gps, events, incomplete bool
		want                    time.Duration
	}{
		{name: "timer events without GPS", events: true, want: 80 * time.Second},
		{name: "session timer without events", want: 90 * time.Second},
		{name: "incomplete events use session timer", events: true, incomplete: true, want: 90 * time.Second},
		{name: "GPS removes stops while the timer runs", events: true, gps: true, want: 60 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			start := time.Date(2026, 1, 1, 8, 0, 0, 0, time.UTC)
			f, err := fit.NewFile(fit.FileTypeActivity, fit.NewHeader(fit.V20, true))
			if err != nil {
				t.Fatal(err)
			}
			f.FileId.Type, f.FileId.TimeCreated = fit.FileTypeActivity, start
			file, err := f.Activity()
			if err != nil {
				t.Fatal(err)
			}
			session := fit.NewSessionMsg()
			session.Sport, session.StartTime, session.Timestamp = fit.SportCycling, start, start.Add(100*time.Second)
			session.TotalElapsedTime, session.TotalTimerTime = 100000, 90000
			file.Sessions = append(file.Sessions, session)
			distance := 0.0
			for i := 0; i <= 100; i++ {
				if i > 0 && (i <= 20 || i > 40) && (i <= 60 || i > 80) {
					distance += 7
				}
				record := fit.NewRecordMsg()
				record.Timestamp = start.Add(time.Duration(i) * time.Second)
				if tc.gps {
					record.PositionLat = fit.NewLatitudeDegrees(50.8 + distance/111195)
					record.PositionLong = fit.NewLongitudeDegrees(4.4)
				}
				file.Records = append(file.Records, record)
			}
			if tc.events {
				for i, seconds := range []int{0, 20, 40, 100} {
					if tc.incomplete && i == 3 {
						break
					}
					event := fit.NewEventMsg()
					event.Event = fit.EventTimer
					event.EventType = []fit.EventType{fit.EventTypeStart, fit.EventTypeStop, fit.EventTypeStart, fit.EventTypeStopAll}[i]
					event.Timestamp = start.Add(time.Duration(seconds) * time.Second)
					file.Events = append(file.Events, event)
				}
			}
			var raw bytes.Buffer
			if err := fit.Encode(&raw, f, binary.LittleEndian); err != nil {
				t.Fatal(err)
			}
			p, st, timer, err := ParseWithTimer("ride.fit", raw.Bytes())
			if err != nil || !timer {
				t.Fatalf("FIT timer present = %t, error %v", timer, err)
			}
			if elapsed := p.GetElapsedDuration().AsDuration(); elapsed != 100*time.Second || st.GetSampleCount() != 101 {
				t.Fatalf("elapsed %s, samples %d", elapsed, st.GetSampleCount())
			}
			margin := time.Duration(0)
			if tc.gps {
				margin = 3 * time.Second
			}
			if got := p.GetMovingDuration().AsDuration(); got < tc.want-margin || got > tc.want+margin {
				t.Fatalf("moving time %s, want %s ± %s", got, tc.want, margin)
			}
		})
	}
}

func TestReferenceFITSessionMeasurements(t *testing.T) {
	start := time.Date(2026, 3, 29, 0, 59, 30, 0, time.UTC)
	f, err := fit.NewFile(fit.FileTypeActivity, fit.NewHeader(fit.V20, true))
	if err != nil {
		t.Fatal(err)
	}
	f.FileId.Type, f.FileId.TimeCreated = fit.FileTypeActivity, start
	file, err := f.Activity()
	if err != nil {
		t.Fatal(err)
	}
	s := fit.NewSessionMsg()
	s.Sport, s.SubSport = fit.SportCycling, fit.SubSportVirtualActivity
	s.StartTime, s.Timestamp = start, start.Add(time.Minute)
	s.TotalElapsedTime, s.TotalTimerTime = 60_000, 58_000
	s.TotalDistance, s.MaxSpeed = 32_500, 8_500 // 1/100 m, 1/1000 m/s.
	s.AvgHeartRate, s.MaxHeartRate = 140, 155
	s.AvgPower, s.MaxPower, s.NormalizedPower = 184, 260, 220
	s.AvgCadence, s.MaxCadence = 84, 97
	s.TotalAscent, s.TotalDescent, s.TotalCalories = 50, 14, 42
	s.TrainingStressScore, s.IntensityFactor = 125, 850
	file.Sessions = append(file.Sessions, s)
	var raw bytes.Buffer
	if err := fit.Encode(&raw, f, binary.LittleEndian); err != nil {
		t.Fatal(err)
	}
	payload, _, err := Parse("trainer.fit", raw.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	got := payload.Summary
	if !payload.IsVirtual || payload.MovingDuration.AsDuration() != 58*time.Second ||
		got.GetDistanceM() != 325 || got.GetMaxSpeedMps() != 8.5 ||
		got.GetAvgHeartRateBpm() != 140 || got.GetMaxHeartRateBpm() != 155 ||
		got.GetAvgPowerW() != 184 || got.GetMaxPowerW() != 260 || got.GetNormalizedPowerW() != 220 ||
		got.GetAvgCadence() != 84 || got.GetMaxCadence() != 97 ||
		got.GetElevationGainM() != 50 || got.GetElevationLossM() != 14 || got.GetCaloriesKcal() != 42 ||
		got.GetTss() != 12.5 || got.GetIntensityFactor() != 0.85 {
		t.Fatalf("FIT session measurements = %v", payload)
	}
}
