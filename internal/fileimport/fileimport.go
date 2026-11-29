// Package fileimport decodes user-supplied activity input (GPX/TCX/FIT files,
// manual entries) into the typed payload the worker ingest path takes.
package fileimport

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/tormoder/fit"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	cairnv1 "github.com/opencairn-org/cairn-core/gen/proto/cairn/v1"
	"github.com/opencairn-org/cairn-core/internal/domain"
	"github.com/opencairn-org/cairn-core/internal/protoconv"
)

// Ext returns the lower-cased extension (with dot) of a filename.
func Ext(filename string) string {
	if i := strings.LastIndex(filename, "."); i >= 0 {
		return strings.ToLower(filename[i:])
	}
	return ""
}

// ContentType maps a file extension to a content type for the archived raw
// blob (so a later download serves it with a sensible type).
func ContentType(ext string) string {
	switch ext {
	case ".gpx":
		return "application/gpx+xml"
	case ".tcx":
		return "application/vnd.garmin.tcx+xml"
	case ".fit":
		return "application/vnd.ant.fit"
	default:
		return "application/octet-stream"
	}
}

// Parse decodes a GPX, TCX or FIT file, dispatching on extension / content sniffing.
func Parse(filename string, raw []byte) (*cairnv1.ActivitySourcePayload, *cairnv1.ActivityStream, error) {
	payload, stream, _, err := ParseWithTimer(filename, raw)
	return payload, stream, err
}

// ParseWithTimer also reports whether the file provided reliable FIT timer data.
func ParseWithTimer(filename string, raw []byte) (*cairnv1.ActivitySourcePayload, *cairnv1.ActivityStream, bool, error) {
	name := strings.ToLower(filename)
	head := strings.ToLower(string(raw[:min(512, len(raw))]))
	switch {
	case strings.HasSuffix(name, ".gpx") || strings.Contains(head, "<gpx"):
		p, st, err := parseGPX(raw)
		return p, st, false, err
	case strings.HasSuffix(name, ".tcx") || strings.Contains(head, "trainingcenterdatabase"):
		p, st, err := parseTCX(raw)
		return p, st, false, err
	case strings.HasSuffix(name, ".fit") || (len(raw) > 12 && string(raw[8:12]) == ".FIT"):
		return parseFIT(raw)
	}
	return nil, nil, false, fmt.Errorf("unrecognised file type %q (supported: .gpx, .tcx, .fit)", filename)
}

// ---------------------------------------------------------------------------
// GPX
// ---------------------------------------------------------------------------

type gpxFile struct {
	XMLName xml.Name `xml:"gpx"`
	Trk     []struct {
		Name string `xml:"name"`
		Type string `xml:"type"`
		Seg  []struct {
			Pt []gpxPt `xml:"trkpt"`
		} `xml:"trkseg"`
	} `xml:"trk"`
}

type gpxPt struct {
	Lat  *float64 `xml:"lat,attr"`
	Lon  *float64 `xml:"lon,attr"`
	Ele  *float64 `xml:"ele"`
	Time string   `xml:"time"`
	Ext  struct {
		// Garmin TrackPointExtension (matched by local name, ignoring ns).
		HR    *int     `xml:"TrackPointExtension>hr"`
		Cad   *int     `xml:"TrackPointExtension>cad"`
		ATemp *float64 `xml:"TrackPointExtension>atemp"`
		// Power conventions vary across exporters.
		Power        *int `xml:"power"`
		PowerInWatts *int `xml:"PowerInWatts"`
	} `xml:"extensions"`
}

func parseGPX(raw []byte) (*cairnv1.ActivitySourcePayload, *cairnv1.ActivityStream, error) {
	var g gpxFile
	if err := xml.Unmarshal(raw, &g); err != nil { //nolint:gosec // G709: encoding/xml resolves no external entities; decodes into a fixed struct
		return nil, nil, fmt.Errorf("gpx: %w", err)
	}
	if len(g.Trk) == 0 {
		return nil, nil, fmt.Errorf("gpx: no tracks")
	}

	b := newActivityBuilder(g.Trk[0].Name, g.Trk[0].Type)
	for _, trk := range g.Trk {
		for _, seg := range trk.Seg {
			if len(b.pts) > 0 && len(seg.Pt) > 0 {
				b.add(samplePoint{})
			}
			for _, p := range seg.Pt {
				b.add(p.sample())
			}
		}
	}
	return b.finish()
}

func (p gpxPt) sample() samplePoint {
	t, _ := time.Parse(time.RFC3339, p.Time)
	power := p.Ext.Power
	if power == nil {
		power = p.Ext.PowerInWatts
	}
	point := samplePoint{
		Time: t,
		Alt:  p.Ele, HR: p.Ext.HR, Cad: p.Ext.Cad, Power: power, Temp: p.Ext.ATemp,
	}
	if p.Lat != nil && p.Lon != nil {
		point.HasLatLon, point.Lat, point.Lon = true, *p.Lat, *p.Lon
	}
	return point
}

// ---------------------------------------------------------------------------
// TCX
// ---------------------------------------------------------------------------

type tcxFile struct {
	XMLName    xml.Name `xml:"TrainingCenterDatabase"`
	Activities struct {
		Activity []struct {
			Sport string `xml:"Sport,attr"`
			Lap   []struct {
				Tracks []struct {
					Pt []tcxPt `xml:"Trackpoint"`
				} `xml:"Track"`
			} `xml:"Lap"`
		} `xml:"Activity"`
	} `xml:"Activities"`
}

type tcxPt struct {
	Time     string `xml:"Time"`
	Position *struct {
		Lat float64 `xml:"LatitudeDegrees"`
		Lon float64 `xml:"LongitudeDegrees"`
	} `xml:"Position"`
	Alt   *float64 `xml:"AltitudeMeters"`
	Dist  *float64 `xml:"DistanceMeters"`
	Cad   *int     `xml:"Cadence"`
	HRBpm *struct {
		Value int `xml:"Value"`
	} `xml:"HeartRateBpm"`
	Ext struct {
		Watts *int     `xml:"TPX>Watts"`
		Speed *float64 `xml:"TPX>Speed"`
	} `xml:"Extensions"`
}

func parseTCX(raw []byte) (*cairnv1.ActivitySourcePayload, *cairnv1.ActivityStream, error) {
	var x tcxFile
	if err := xml.Unmarshal(raw, &x); err != nil { //nolint:gosec // G709: encoding/xml resolves no external entities; decodes into a fixed struct
		return nil, nil, fmt.Errorf("tcx: %w", err)
	}
	if len(x.Activities.Activity) == 0 {
		return nil, nil, fmt.Errorf("tcx: no activities")
	}
	act := x.Activities.Activity[0]

	b := newActivityBuilder("", act.Sport)
	for _, lap := range act.Lap {
		for i, track := range lap.Tracks {
			if i > 0 && len(track.Pt) > 0 {
				b.add(samplePoint{})
			}
			for _, point := range track.Pt {
				b.add(point.sample())
			}
		}
	}
	return b.finish()
}

func (p tcxPt) sample() samplePoint {
	t, _ := time.Parse(time.RFC3339, p.Time)
	sp := samplePoint{Time: t, Alt: p.Alt, Dist: p.Dist, Cad: p.Cad, Power: p.Ext.Watts, Speed: p.Ext.Speed}
	if p.Position != nil {
		sp.HasLatLon, sp.Lat, sp.Lon = true, p.Position.Lat, p.Position.Lon
	}
	if p.HRBpm != nil {
		sp.HR = &p.HRBpm.Value
	}
	return sp
}

// ---------------------------------------------------------------------------
// FIT (Garmin/Wahoo/etc. binary)
// ---------------------------------------------------------------------------

func parseFIT(raw []byte) (*cairnv1.ActivitySourcePayload, *cairnv1.ActivityStream, bool, error) {
	f, err := fit.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, nil, false, fmt.Errorf("fit: %w", err)
	}
	act, err := f.Activity()
	if err != nil {
		return nil, nil, false, fmt.Errorf("fit: not an activity file: %w", err)
	}

	sport := ""
	if len(act.Sessions) > 0 {
		sport = act.Sessions[0].Sport.String()
	}

	b := newActivityBuilder("", sport)
	for _, rec := range act.Records {
		point := fitRecordSample(rec)
		if sport == fit.SportRunning.String() && point.Cad != nil {
			point.Cad = new(2 * *point.Cad)
		}
		b.add(point)
	}
	return finishFIT(b, act)
}

// fitRecordSample converts one FIT record, skipping invalid (sentinel) fields.
func fitRecordSample(rec *fit.RecordMsg) samplePoint {
	sp := samplePoint{Time: rec.Timestamp}
	if fit.IsBaseTime(sp.Time) {
		sp.Time = time.Time{}
	}
	if !rec.PositionLat.Invalid() && !rec.PositionLong.Invalid() {
		sp.HasLatLon = true
		sp.Lat = rec.PositionLat.Degrees()
		sp.Lon = rec.PositionLong.Degrees()
	}
	alt := rec.GetEnhancedAltitudeScaled()
	if math.IsNaN(alt) {
		alt = rec.GetAltitudeScaled()
	}
	if !math.IsNaN(alt) {
		sp.Alt = &alt
	}
	if v := rec.GetDistanceScaled(); !math.IsNaN(v) {
		sp.Dist = &v
	}
	speed := rec.GetEnhancedSpeedScaled()
	if math.IsNaN(speed) {
		speed = rec.GetSpeedScaled()
	}
	if !math.IsNaN(speed) {
		sp.Speed = &speed
	}
	if rec.HeartRate != 0xFF {
		hr := int(rec.HeartRate)
		sp.HR = &hr
	}
	if rec.Cadence != 0xFF {
		c := int(rec.Cadence)
		sp.Cad = &c
	}
	if rec.Power != 0xFFFF {
		p := int(rec.Power)
		sp.Power = &p
	}
	if rec.Temperature != 0x7F {
		t := float64(rec.Temperature)
		sp.Temp = &t
	}
	return sp
}

// ---------------------------------------------------------------------------
// Shared builder: points → typed payload + column stream
// ---------------------------------------------------------------------------

type samplePoint struct {
	Time      time.Time
	HasLatLon bool
	Lat, Lon  float64
	Alt       *float64
	Dist      *float64
	Speed     *float64
	HR        *int
	Cad       *int
	Power     *int
	Temp      *float64
}

type activityBuilder struct {
	name, sport string
	pts         []samplePoint
}

func newActivityBuilder(name, sport string) *activityBuilder {
	return &activityBuilder{name: name, sport: sport}
}

func (b *activityBuilder) add(p samplePoint) {
	b.pts = append(b.pts, p)
}

// columns accumulates the per-sample stream columns and running totals.
type columns struct {
	lat, lon, alt, dist, speed, temp              []float64
	hr, power, cad                                []int32
	haveLL, haveAlt, haveDist                     bool
	haveSpeed, haveHR, havePow, haveCad, haveTemp bool
	cumDist                                       float64
	sensorPresence                                []byte
}

func newColumns(n int) *columns {
	return &columns{
		lat: mkF(n), lon: mkF(n), alt: mkF(n), dist: mkF(n), speed: mkF(n),
		hr: mkI(n), power: mkI(n), cad: mkI(n),
		temp: mkF(n), sensorPresence: make([]byte, n),
	}
}

// clampInt32 converts an int sample value, saturating at the int32 range.
func clampInt32(v int) int32 {
	return int32(max(math.MinInt32, min(v, math.MaxInt32))) //nolint:gosec // G115: clamped to int32 range
}

// addGeo records position, distance and altitude for sample i.
func (c *columns) addGeo(pts []samplePoint, i int, recordedDistance bool) {
	p := pts[i]
	if p.hasValidPosition() {
		c.lat[i], c.lon[i] = p.Lat, p.Lon
		c.haveLL = true
		if i > 0 && pts[i-1].hasValidPosition() && recordingSeconds(pts[i-1], p) > 0 {
			from := domain.GeoPoint{Lat: pts[i-1].Lat, Lon: pts[i-1].Lon}
			to := domain.GeoPoint{Lat: p.Lat, Lon: p.Lon}
			c.cumDist += domain.HaversineMeters(from, to)
		}
	}
	if p.Dist != nil && *p.Dist >= 0 && !math.IsInf(*p.Dist, 0) {
		c.dist[i] = *p.Dist
		c.haveDist = true
	} else if p.hasValidPosition() && !recordedDistance {
		c.dist[i] = c.cumDist
		c.haveDist = true
	}
	if domain.ValidRecordingAltitude(domain.StreamSample{AltitudeM: p.Alt}) {
		c.alt[i] = *p.Alt
		c.haveAlt = true
	}
}

// addSensors records speed, HR, power, cadence and temperature for sample i.
func (c *columns) addSensors(p samplePoint, i int) {
	if p.Speed != nil && *p.Speed >= 0 && !math.IsInf(*p.Speed, 0) {
		c.speed[i] = *p.Speed
		c.haveSpeed = true
	}
	hr, power, cadence := usableSensor(p.HR, 1), usableSensor(p.Power, 0), usableSensor(p.Cad, 0)
	c.sensorPresence[i] = protoconv.SensorPresence(hr, power, cadence)
	if hr {
		c.hr[i] = clampInt32(*p.HR)
		c.haveHR = true
	}
	if power {
		c.power[i] = clampInt32(*p.Power)
		c.havePow = true
	}
	if cadence {
		c.cad[i] = clampInt32(*p.Cad)
		c.haveCad = true
	}
	if p.Temp != nil {
		c.temp[i] = *p.Temp
		c.haveTemp = true
	}
}

// fillStream attaches the present columns to st and lists their channels.
func (c *columns) fillStream(st *cairnv1.ActivityStream) {
	var ch []cairnv1.StreamChannel
	if c.haveLL {
		st.Latitude, st.Longitude = c.lat, c.lon
		ch = append(ch, cairnv1.StreamChannel_STREAM_CHANNEL_LATITUDE, cairnv1.StreamChannel_STREAM_CHANNEL_LONGITUDE)
	}
	if c.haveAlt {
		st.AltitudeM = c.alt
		ch = append(ch, cairnv1.StreamChannel_STREAM_CHANNEL_ALTITUDE)
	}
	if c.haveDist {
		st.DistanceM = c.dist
		ch = append(ch, cairnv1.StreamChannel_STREAM_CHANNEL_DISTANCE)
	}
	if c.haveSpeed {
		st.SpeedMps = c.speed
		ch = append(ch, cairnv1.StreamChannel_STREAM_CHANNEL_SPEED)
	}
	if c.haveHR {
		st.HeartRateBpm = c.hr
		ch = append(ch, cairnv1.StreamChannel_STREAM_CHANNEL_HEART_RATE)
	}
	if c.havePow {
		st.PowerW = c.power
		ch = append(ch, cairnv1.StreamChannel_STREAM_CHANNEL_POWER)
	}
	if c.haveCad {
		st.Cadence = c.cad
		ch = append(ch, cairnv1.StreamChannel_STREAM_CHANNEL_CADENCE)
	}
	if c.haveTemp {
		st.TemperatureC = c.temp
		ch = append(ch, cairnv1.StreamChannel_STREAM_CHANNEL_TEMPERATURE)
	}
	if c.haveHR || c.havePow || c.haveCad {
		st.SensorPresence = c.sensorPresence
	}
	st.Channels = ch
}

func (b *activityBuilder) finish() (*cairnv1.ActivitySourcePayload, *cairnv1.ActivityStream, error) {
	return b.finishWithin(time.Time{}, time.Time{})
}

func (b *activityBuilder) finishWithin(recordedStart, recordedEnd time.Time) (*cairnv1.ActivitySourcePayload, *cairnv1.ActivityStream, error) {
	pts := b.pts
	for len(pts) > 0 && pts[0].Time.IsZero() {
		pts = pts[1:]
	}
	for len(pts) > 0 && pts[len(pts)-1].Time.IsZero() {
		pts = pts[:len(pts)-1]
	}
	if len(pts) == 0 && recordedStart.IsZero() {
		return nil, nil, fmt.Errorf("no timestamped track points")
	}
	start, end := trackTimeBounds(pts, recordedStart, recordedEnd)

	typ, disc := mapSport(b.sport)
	title := b.name
	if title == "" {
		title = "Imported Activity"
	}

	n := len(pts)
	st := &cairnv1.ActivityStream{SampleCount: clampInt32(n), ResolutionHz: 1.0}
	st.TimeS = make([]float64, n)

	c := newColumns(n)
	recordedDistance := false
	for _, p := range pts {
		recordedDistance = recordedDistance || p.Dist != nil
	}
	for i, p := range pts {
		if p.Time.IsZero() {
			// NaN marks a recording boundary. The stored stream preserves
			// the skipped ordinal even though there is no timestamp to store.
			st.TimeS[i] = math.NaN()
			continue
		}
		st.TimeS[i] = p.Time.Sub(start).Seconds()
		c.addGeo(pts, i, recordedDistance)
		c.addSensors(p, i)
	}
	c.fillStream(st)

	payload := &cairnv1.ActivitySourcePayload{
		Type:               typ,
		Discipline:         disc,
		ProviderNativeType: b.sport,
		Title:              title,
		StartTime:          timestamppb.New(start.UTC()),
		EndTime:            timestamppb.New(end.UTC()),
		ElapsedDuration:    durationpb.New(end.Sub(start)),
		MovingDuration:     durationpb.New(end.Sub(start)),
		Timezone:           "UTC",
		CustomSubtype:      runningSubtype(b.sport),
		Summary:            c.summary(pts),
	}
	return payload, st, nil
}

func trackTimeBounds(pts []samplePoint, recordedStart, recordedEnd time.Time) (time.Time, time.Time) {
	start, end := recordedStart, recordedEnd
	if len(pts) > 0 {
		trackStart, trackEnd := pts[0].Time, pts[0].Time
		for _, p := range pts[1:] {
			if p.Time.IsZero() {
				continue
			}
			if p.Time.Before(trackStart) {
				trackStart = p.Time
			}
			if p.Time.After(trackEnd) {
				trackEnd = p.Time
			}
		}
		if recordedStart.IsZero() || recordedStart.After(trackStart) || recordedEnd.Before(trackEnd) {
			start, end = trackStart, trackEnd
		}
	}
	return start, end
}

func mapSport(sport string) (cairnv1.ActivityType, cairnv1.Discipline) {
	switch normaliseSport(sport) {
	case "cycling", "ride", "bike", "biking", "bicycle", "bicycling", "roadcycling", "ebiking", "ebikeride",
		"indoorcycling", "virtualride", "handcycle", "handcycling", "spinning":
		return cairnv1.ActivityType_ACTIVITY_TYPE_RIDE, cairnv1.Discipline_DISCIPLINE_RIDE_ROAD
	case "gravelcycling", "gravelride":
		return cairnv1.ActivityType_ACTIVITY_TYPE_RIDE, cairnv1.Discipline_DISCIPLINE_RIDE_GRAVEL
	case "mountainbiking", "mountainbikeride", "mtb":
		return cairnv1.ActivityType_ACTIVITY_TYPE_RIDE, cairnv1.Discipline_DISCIPLINE_RIDE_MTB
	case "cyclocross":
		return cairnv1.ActivityType_ACTIVITY_TYPE_RIDE, cairnv1.Discipline_DISCIPLINE_RIDE_CYCLOCROSS
	case "trackcycling":
		return cairnv1.ActivityType_ACTIVITY_TYPE_RIDE, cairnv1.Discipline_DISCIPLINE_RIDE_TRACK
	case "bmx":
		return cairnv1.ActivityType_ACTIVITY_TYPE_RIDE, cairnv1.Discipline_DISCIPLINE_RIDE_BMX
	case "run", "running", "roadrunning", "roadrun", "virtualrun":
		return cairnv1.ActivityType_ACTIVITY_TYPE_RUN, cairnv1.Discipline_DISCIPLINE_RUN_ROAD
	case "trailrun", "trailrunning":
		return cairnv1.ActivityType_ACTIVITY_TYPE_RUN, cairnv1.Discipline_DISCIPLINE_RUN_TRAIL
	case "trackrun", "trackrunning":
		return cairnv1.ActivityType_ACTIVITY_TYPE_RUN, cairnv1.Discipline_DISCIPLINE_RUN_TRACK
	case "treadmill", "treadmillrun", "treadmillrunning", "indoorrunning":
		return cairnv1.ActivityType_ACTIVITY_TYPE_RUN, cairnv1.Discipline_DISCIPLINE_UNSPECIFIED
	case "hike", "hiking":
		return cairnv1.ActivityType_ACTIVITY_TYPE_HIKE, cairnv1.Discipline_DISCIPLINE_UNSPECIFIED
	case "walk", "walking":
		return cairnv1.ActivityType_ACTIVITY_TYPE_WALK, cairnv1.Discipline_DISCIPLINE_UNSPECIFIED
	case "swim", "swimming":
		return cairnv1.ActivityType_ACTIVITY_TYPE_SWIM, cairnv1.Discipline_DISCIPLINE_UNSPECIFIED
	}
	return cairnv1.ActivityType_ACTIVITY_TYPE_WORKOUT, cairnv1.Discipline_DISCIPLINE_UNSPECIFIED
}

func normaliseSport(raw string) string {
	return strings.NewReplacer(" ", "", "-", "", "_", "").Replace(strings.ToLower(strings.TrimSpace(raw)))
}

func runningSubtype(raw string) string {
	switch normaliseSport(raw) {
	case "treadmill", "treadmillrun", "treadmillrunning", "indoorrunning":
		return "treadmill"
	}
	return ""
}

// ApplyTypeHint selects a sport for a file with blank or generic metadata.
// Numeric GPX type codes vary by exporter and need explicit interpretation.
func ApplyTypeHint(p *cairnv1.ActivitySourcePayload, hint domain.ActivityType) error {
	if hint == "" {
		return nil
	}
	if hint != domain.ActivityTypeRide && hint != domain.ActivityTypeRun {
		return fmt.Errorf("invalid activity type hint %q", hint)
	}
	typ, discipline := mapSport(string(hint))
	if p.Type == typ {
		return nil
	}
	raw := strings.TrimSpace(p.GetProviderNativeType())
	_, numeric := strconv.Atoi(raw)
	if p.Type != cairnv1.ActivityType_ACTIVITY_TYPE_WORKOUT || (raw != "" && raw != "generic" && raw != "Other" && numeric != nil) {
		return fmt.Errorf("activity type conflicts with the original recording")
	}
	p.Type, p.Discipline = typ, discipline
	return nil
}

func mkF(n int) []float64 {
	values := make([]float64, n)
	for i := range values {
		values[i] = math.NaN()
	}
	return values
}
func mkI(n int) []int32 { return make([]int32, n) }

func (p samplePoint) hasValidPosition() bool {
	return p.HasLatLon && p.Lat >= -90 && p.Lat <= 90 && p.Lon >= -180 && p.Lon <= 180 &&
		(p.Lat != 0 || p.Lon != 0)
}
