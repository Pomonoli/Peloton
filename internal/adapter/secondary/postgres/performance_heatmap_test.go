package postgres

import (
	"encoding/binary"
	"math"
	"testing"

	"github.com/opencairn-org/cairn-core/internal/domain/heatmap"
)

func TestHeatmapTilePassagesUsesSignedCoordinates(t *testing.T) {
	bins := []heatmap.Bin{
		{Key: heatmap.Key{Axis: 0, Along: math.MinInt32, Across: 10}, Passages: 1},
		{Key: heatmap.Key{Axis: 0, Along: -15, Across: -100}, Passages: 2},
		{Key: heatmap.Key{Axis: 0, Along: -15, Across: 100}, Passages: 3},
		{Key: heatmap.Key{Axis: 1, Along: math.MaxInt32, Across: -10}, Passages: math.MaxUint32},
	}
	raw, err := binary.Append(nil, binary.LittleEndian, bins)
	if err != nil {
		t.Fatal(err)
	}
	for _, bin := range bins {
		if got, err := heatmapTilePassages(raw, bin.Key); got != bin.Passages || err != nil {
			t.Errorf("key %v: got %d, %v, want %d", bin.Key, got, err, bin.Passages)
		}
	}
	if got, err := heatmapTilePassages(raw, heatmap.Key{Along: -15}); got != 0 || err != nil {
		t.Errorf("missing key: got %d, %v", got, err)
	}
	if _, err := heatmapTilePassages(raw[:len(raw)-1], bins[0].Key); err == nil {
		t.Error("truncated bin accepted")
	}
}
