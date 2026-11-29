package fileimport

import (
	"math"

	"github.com/tormoder/fit"

	cairnv1 "github.com/opencairn-org/cairn-core/gen/proto/cairn/v1"
	"github.com/opencairn-org/cairn-core/internal/domain"
)

// A device summary describes the entire session, including intervals with no
// sensor samples in the file. Keep that measurement when the field is valid.
func applyFITSession(p *cairnv1.ActivitySourcePayload, session *fit.SessionMsg) {
	switch session.SubSport {
	case fit.SubSportSpin, fit.SubSportIndoorCycling:
		p.Type, p.Discipline = cairnv1.ActivityType_ACTIVITY_TYPE_RIDE, cairnv1.Discipline_DISCIPLINE_RIDE_ROAD
	case fit.SubSportVirtualActivity:
		p.IsVirtual = p.Type == cairnv1.ActivityType_ACTIVITY_TYPE_RIDE || p.Type == cairnv1.ActivityType_ACTIVITY_TYPE_RUN
	}
	if p.Type == cairnv1.ActivityType_ACTIVITY_TYPE_RIDE {
		applyFITCyclingDiscipline(p, session.SubSport)
		p.IsEbike = p.IsEbike || session.Sport == fit.SportEBiking
	}

	speedLimit := domain.CyclingMaxSpeedMps
	cadenceFactor := int32(1)
	if p.Type == cairnv1.ActivityType_ACTIVITY_TYPE_RUN {
		applyFITRunningDiscipline(p, session.SubSport)
		speedLimit = domain.RunningMaxSpeedMps
		cadenceFactor = 2 // FIT running cadence is measured in strides, one per foot cycle.
	}

	s := p.Summary
	setFITFloat(&s.DistanceM, session.GetTotalDistanceScaled(), 0, math.MaxFloat64)
	setFITFloat(&s.MaxSpeedMps, session.GetMaxSpeedScaled(), 0, speedLimit)
	setFITFloat(&s.MaxSpeedMps, session.GetEnhancedMaxSpeedScaled(), 0, speedLimit)
	setFITFloat(&s.MinElevationM, session.GetMinAltitudeScaled(), -450, 9000)
	setFITFloat(&s.MinElevationM, session.GetEnhancedMinAltitudeScaled(), -450, 9000)
	setFITFloat(&s.MaxElevationM, session.GetMaxAltitudeScaled(), -450, 9000)
	setFITFloat(&s.MaxElevationM, session.GetEnhancedMaxAltitudeScaled(), -450, 9000)
	setFITFloat(&s.Tss, session.GetTrainingStressScoreScaled(), 0, math.MaxFloat64)
	setFITFloat(&s.IntensityFactor, session.GetIntensityFactorScaled(), 0, math.MaxFloat64)
	setFITFloat(&s.ElevationGainM, fitWholeFloat(session.TotalAscent), 0, math.MaxFloat64)
	setFITFloat(&s.ElevationLossM, fitWholeFloat(session.TotalDescent), 0, math.MaxFloat64)
	if session.AvgHeartRate > 0 && session.AvgHeartRate != math.MaxUint8 {
		s.AvgHeartRateBpm = new(int32(session.AvgHeartRate))
	}
	if session.MaxHeartRate > 0 && session.MaxHeartRate != math.MaxUint8 {
		s.MaxHeartRateBpm = new(int32(session.MaxHeartRate))
	}
	if session.AvgCadence != math.MaxUint8 {
		s.AvgCadence = new(cadenceFactor * int32(session.AvgCadence))
	}
	if session.MaxCadence != math.MaxUint8 {
		s.MaxCadence = new(cadenceFactor * int32(session.MaxCadence))
	}
	setFITWhole(&s.AvgPowerW, session.AvgPower)
	setFITWhole(&s.MaxPowerW, session.MaxPower)
	setFITWhole(&s.NormalizedPowerW, session.NormalizedPower)
	setFITWhole(&s.CaloriesKcal, session.TotalCalories)
}

func applyFITCyclingDiscipline(p *cairnv1.ActivitySourcePayload, sport fit.SubSport) {
	switch sport {
	case fit.SubSportMountain, fit.SubSportDownhill, fit.SubSportEBikeMountain:
		p.Discipline = cairnv1.Discipline_DISCIPLINE_RIDE_MTB
		p.IsEbike = sport == fit.SubSportEBikeMountain
	case fit.SubSportGravelCycling:
		p.Discipline = cairnv1.Discipline_DISCIPLINE_RIDE_GRAVEL
	case fit.SubSportCyclocross:
		p.Discipline = cairnv1.Discipline_DISCIPLINE_RIDE_CYCLOCROSS
	case fit.SubSportTrackCycling:
		p.Discipline = cairnv1.Discipline_DISCIPLINE_RIDE_TRACK
	case fit.SubSportBmx:
		p.Discipline = cairnv1.Discipline_DISCIPLINE_RIDE_BMX
	case fit.SubSportEBikeFitness:
		p.IsEbike = true
	}
}

func setFITFloat(field **float64, value, minimum, maximum float64) {
	if value >= minimum && value <= maximum {
		*field = &value
	}
}

func fitWholeFloat(value uint16) float64 {
	if value == math.MaxUint16 {
		return math.NaN()
	}
	return float64(value)
}

func setFITWhole(field **int32, value uint16) {
	if value != math.MaxUint16 {
		*field = new(int32(value))
	}
}

func applyFITRunningDiscipline(p *cairnv1.ActivitySourcePayload, sport fit.SubSport) {
	switch sport {
	case fit.SubSportTrail:
		p.Discipline = cairnv1.Discipline_DISCIPLINE_RUN_TRAIL
	case fit.SubSportTrack:
		p.Discipline = cairnv1.Discipline_DISCIPLINE_RUN_TRACK
	case fit.SubSportTreadmill, fit.SubSportIndoorRunning:
		p.Discipline = cairnv1.Discipline_DISCIPLINE_UNSPECIFIED
		p.CustomSubtype = "treadmill"
	}
}
