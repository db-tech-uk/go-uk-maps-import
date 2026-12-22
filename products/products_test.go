package products

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"go-uk-maps-import/database/types"
)

func TestParse(t *testing.T) {
	tests := []struct {
		list string
		want []string
	}{
		{"", []string{District}},
		{"  ", []string{District}},
		{"boundaryline,openrivers", []string{BoundaryLine, OpenRivers}},
		{"OpenRivers, district", []string{OpenRivers, District}},
		{"raster-250k,raster-250k", []string{Raster250k}},
		{"district-raster", []string{DistrictRaster}},
	}

	for _, tt := range tests {
		ps, err := Parse(tt.list)
		if err != nil {
			t.Fatalf("Parse(%q): %v", tt.list, err)
		}

		got := make([]string, 0, len(ps))
		for _, p := range ps {
			got = append(got, p.ID)
		}

		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("Parse(%q) = %v, want %v", tt.list, got, tt.want)
		}
	}
}

func TestParseUnknown(t *testing.T) {
	_, err := Parse("boundaryline,zoomstack")
	if !errors.Is(err, ErrUnknown) {
		t.Fatalf("error %v, want ErrUnknown", err)
	}

	for _, want := range append([]string{`"zoomstack"`}, IDs()...) {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %s", err, want)
		}
	}
}

// District's layers are its existing ones, column for column, so importing it
// is unchanged.
func TestDistrictLayersUnchanged(t *testing.T) {
	p, _ := Get(District)

	if got := LayerTypes([]Product{p}); !reflect.DeepEqual(got, types.MapLayers) {
		t.Errorf("District's layers differ from types.MapLayers:\n%v\n%v", got, types.MapLayers)
	}
}

// Each product's layers have names of their own, apart from District's, and
// every column has a database type.
func TestLayersKeptApart(t *testing.T) {
	seen := map[string]string{}

	for _, id := range IDs() {
		p, _ := Get(id)

		for _, l := range p.Layers {
			if other, dup := seen[l.Name]; dup {
				t.Errorf("layer %s is in %s and %s", l.Name, other, id)
			}

			seen[l.Name] = id

			if id != District && !strings.HasPrefix(l.Name, id+"_") {
				t.Errorf("%s layer %s does not start with the product's id", id, l.Name)
			}

			if len(l.Name) > 64 {
				t.Errorf("%s: %d characters, over MySQL's 64 for a database name", l.Name, len(l.Name))
			}

			for _, c := range l.Columns() {
				if _, ok := types.FieldTypes[c]; !ok {
					t.Errorf("%s column %s has no database type", l.Name, c)
				}
			}

			for col := range l.Map {
				if !contains(l.Fields, col) {
					t.Errorf("%s maps a source field to %s, which is not one of its columns", l.Name, col)
				}
			}
		}
	}
}

func TestBoundaryLine(t *testing.T) {
	p, _ := Get(BoundaryLine)

	var lines, polygons int

	for _, l := range p.Layers {
		switch l.Storage {
		case Lines:
			lines++
		case Polygons:
			polygons++
		case Whole:
			t.Errorf("%s is stored whole per sub-square, which would copy large areas many times", l.Name)
		}
	}

	// 17 area layers as lines and polygons, and high water as lines
	if lines != 18 || polygons != 17 {
		t.Errorf("%d line and %d polygon layers, want 18 and 17", lines, polygons)
	}
}

func TestOpenRivers(t *testing.T) {
	p, _ := Get(OpenRivers)

	if len(p.Layers) != 1 || p.Layers[0].Name != "openrivers_watercourse_link" || p.Layers[0].IDField != "identifier" {
		t.Fatalf("Open Rivers layers %+v, want watercourse_link by identifier", p.Layers)
	}

	for _, f := range []string{"FORM", "FICTITIOUS", "NAME1"} {
		if !contains(p.Layers[0].Fields, f) {
			t.Errorf("watercourse_link lacks %s", f)
		}
	}
}

func TestRastersHaveNoLayers(t *testing.T) {
	for _, id := range []string{DistrictRaster, Raster250k} {
		p, _ := Get(id)
		if p.Kind != Raster || len(p.Layers) != 0 {
			t.Errorf("%s: kind %v with %d layers, want a raster with none", id, p.Kind, len(p.Layers))
		}
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}

	return false
}
