package database

import (
	"reflect"
	"testing"
)

func TestByLayer(t *testing.T) {
	counts := TablesInfo{"road.sd": 3, "road.se": 4, "building.sd": 5, "building.nz": 0}

	want := map[string]int{"road": 7, "building": 5}
	if got := counts.ByLayer(); !reflect.DeepEqual(got, want) {
		t.Errorf("by layer %v, want %v", got, want)
	}
}
