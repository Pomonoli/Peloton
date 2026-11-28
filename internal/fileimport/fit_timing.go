package fileimport

import (
	"math"
	"time"

	"github.com/tormoder/fit"
	"google.golang.org/protobuf/types/known/durationpb"

	cairnv1 "github.com/opencairn-org/cairn-core/gen/proto/cairn/v1"
	"github.com/opencairn-org/cairn-core/internal/domain"
	"github.com/opencairn-org/cairn-core/internal/protoconv"
)

func finishFIT(b *activityBuilder, file *fit.ActivityFile) (*cairnv1.ActivitySourcePayload, *cairnv1.ActivityStream, bool, error) {
	fileStart, fileEnd, sessionTimer := fitSessionTime(file)
	windows, timer := fitTimerEvents(file.Events)
	if fileStart.IsZero() && len(windows) > 0 {
		fileStart, fileEnd = windows[0].Start, windows[len(windows)-1].End
	}
	p, st, err := b.finishWithin(fileStart, fileEnd)
	if err != nil {
		return nil, nil, false, err
	}
	start, end, elapsed := p.GetStartTime().AsTime(), p.GetEndTime().AsTime(), p.GetElapsedDuration().AsDuration()
	fillFITSessionDistance(p, file)
	if len(windows) > 0 && (windows[0].Start.Before(start) || windows[len(windows)-1].End.After(end)) {
		windows, timer = nil, 0
	}
	if timer <= 0 {
		timer = sessionTimer
		if timer <= 0 && file.Activity != nil {
			timer = fitDuration(file.Activity.GetTotalTimerTimeScaled())
		}
	}
	if timer <= 0 || timer > elapsed {
		return p, st, false, nil
	}

	moving := fitMovingTime(p.GetType(), st, start, windows, timer, elapsed)
	p.MovingDuration = durationpb.New(moving)
	return p, st, true, nil
}

func fillFITSessionDistance(p *cairnv1.ActivitySourcePayload, file *fit.ActivityFile) {
	if p.Summary.DistanceM == nil && len(file.Sessions) == 1 {
		distance := file.Sessions[0].GetTotalDistanceScaled()
		if distance >= 0 {
			p.Summary.DistanceM = &distance
		}
	}
}

func fitMovingTime(typ cairnv1.ActivityType, st *cairnv1.ActivityStream, start time.Time, windows []domain.RecordingInterval, timer, elapsed time.Duration) time.Duration {
	moving := timer
	if typ == cairnv1.ActivityType_ACTIVITY_TYPE_RIDE || typ == cairnv1.ActivityType_ACTIVITY_TYPE_WORKOUT {
		coverage := elapsed
		if len(windows) > 0 {
			coverage = timer
		}
		samples := protoconv.ActivityStreamSamplesFromProto(st, start)
		if estimate, ok := domain.EstimateGPSMovingTime(samples, coverage, windows); ok {
			moving = min(estimate, timer)
		}
	}
	return moving
}

func fitSessionTime(file *fit.ActivityFile) (start, end time.Time, timer time.Duration) {
	validTimer := len(file.Sessions) > 0
	validBounds := validTimer
	for _, session := range file.Sessions {
		begin := session.StartTime
		d := fitDuration(session.GetTotalElapsedTimeScaled())
		active := fitDuration(session.GetTotalTimerTimeScaled())
		validTimer = validTimer && active > 0 && (d == 0 || active <= d)
		timer += active
		if !validFITTime(begin) || d <= 0 {
			validBounds = false
			continue
		}
		finish := fitSessionEnd(begin, session.Timestamp, d)
		if start.IsZero() || begin.Before(start) {
			start = begin
		}
		if finish.After(end) {
			end = finish
		}
	}
	if !validTimer {
		timer = 0
	}
	if !validBounds {
		start, end = time.Time{}, time.Time{}
	}
	return start, end, timer
}

func fitSessionEnd(begin, timestamp time.Time, d time.Duration) time.Time {
	finish := begin.Add(d)
	// Some devices report whole-second session end timestamps.
	if validFITTime(timestamp) && timestamp.After(finish) && timestamp.Sub(finish) <= time.Second {
		finish = timestamp
	}
	return finish
}

func fitDuration(seconds float64) time.Duration {
	if math.IsNaN(seconds) || seconds <= 0 {
		return 0
	}
	return time.Duration(math.Round(seconds * float64(time.Second)))
}

func validFITTime(t time.Time) bool {
	return !t.IsZero() && !fit.IsBaseTime(t)
}

// fitTimerEvents uses complete start/stop pairs. An incomplete or inconsistent
// event log falls back to the device's recorded timer total.
func fitTimerEvents(events []*fit.EventMsg) ([]domain.RecordingInterval, time.Duration) {
	var timer fitTimer
	for _, event := range events {
		if event.Event != fit.EventTimer || !validFITTime(event.Timestamp) {
			continue
		}
		if !timer.record(event.Timestamp, event.EventType) {
			return nil, 0
		}
	}
	if !timer.running.IsZero() {
		return nil, 0
	}
	return timer.windows, timer.total
}

type fitTimer struct {
	windows           []domain.RecordingInterval
	previous, running time.Time
	total             time.Duration
}

func (timer *fitTimer) record(t time.Time, event fit.EventType) bool {
	if t.Before(timer.previous) {
		return false
	}
	switch event {
	case fit.EventTypeStart:
		if !timer.running.IsZero() && !timer.running.Equal(t) {
			return false
		}
		timer.running = t
	case fit.EventTypeStop, fit.EventTypeStopAll, fit.EventTypeStopDisable, fit.EventTypeStopDisableAll:
		// Some files emit both Stop and StopAll at the same instant.
		if timer.running.IsZero() && t.Equal(timer.previous) {
			return true
		}
		if timer.running.IsZero() || !t.After(timer.running) {
			return false
		}
		timer.windows = append(timer.windows, domain.RecordingInterval{Start: timer.running, End: t})
		timer.total += t.Sub(timer.running)
		timer.running = time.Time{}
	default:
		return true
	}
	timer.previous = t
	return true
}
