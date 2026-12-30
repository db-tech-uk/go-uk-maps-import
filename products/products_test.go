package products

import (
	"errors"
	"reflect"
	"slices"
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
		{"openrivers,openrivers", []string{OpenRivers}},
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
	_, err := Parse("boundaryline,openroads")
	if !errors.Is(err, ErrUnknown) {
		t.Fatalf("error %v, want ErrUnknown", err)
	}

	for _, want := range append([]string{`"openroads"`}, IDs()...) {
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
		case Whole, Areas, Single, Words:
			t.Errorf("%s is stored as %v, not as Boundary-Line's outlines and polygons", l.Name, l.Storage)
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

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}

	return false
}

// OpenMap Local is District's layers, less those it lacks (administrative
// boundaries, ornaments and spot heights), plus important buildings and car
// charging points, each found in every square's download by its file name.
func TestOpenMapLocal(t *testing.T) {
	p, ok := Get(OpenMapLocal)
	if !ok {
		t.Fatal("no openmaplocal product")
	}

	if p.Download.Product != "OpenMapLocal" || p.Download.Area != "" {
		t.Errorf("download %+v, want OpenMapLocal per 100 km square", p.Download)
	}

	want := map[string]bool{"important_building": true, "car_charging_point": true}

	for name := range types.MapLayers {
		switch name {
		case "administrative_boundary", "ornament", "spot_height":
		default:
			want[name] = true
		}
	}

	if len(p.Layers) != len(want) {
		t.Errorf("%d layers, want %d", len(p.Layers), len(want))
	}

	for _, l := range p.Layers {
		name := strings.TrimPrefix(l.Name, OpenMapLocal+"_")
		if !want[name] {
			t.Errorf("unexpected layer %s", l.Name)
		}

		if l.Storage != Whole || l.IDField != "ID" || !l.IsPattern() || !strings.HasPrefix(l.Source, "??_") {
			t.Errorf("%s: storage %v, id %q, source %q; want whole, by ID, from every square", l.Name, l.Storage, l.IDField, l.Source)
		}

		// District's columns for the same layer are all here, in the same order
		if district, ok := types.MapLayers[name]; ok {
			cols := l.Columns()
			for _, c := range district {
				if !contains(cols, c) {
					t.Errorf("%s lacks District's column %s", l.Name, c)
				}
			}
		}

		for _, f := range l.Fields {
			if l.Map[f] != f {
				t.Errorf("%s: column %s is filled from %q, want the source field of the same name", l.Name, f, l.Map[f])
			}
		}
	}
}

func TestIsPattern(t *testing.T) {
	for src, want := range map[string]bool{"??_Road.shp": true, "*_Road.shp": true, "data/WatercourseLink.shp": false} {
		if got := (Layer{Source: src}).IsPattern(); got != want {
			t.Errorf("%q: IsPattern %v, want %v", src, got, want)
		}
	}
}

// Zoomstack's layers come from its GeoPackage's tables, split by the zooms
// their classes are drawn at; those drawn zoomed out are kept in 100 km
// squares, and land and national roads have simplified copies for them.
func TestZoomstack(t *testing.T) {
	p, ok := Get(Zoomstack)
	if !ok {
		t.Fatal("no zoomstack product")
	}

	if p.Download.Product != "OpenZoomstack" || p.Download.Format != "GeoPackage" || p.Download.Area != "GB" {
		t.Errorf("download %+v, want the GB GeoPackage", p.Download)
	}

	tables := map[string]bool{}
	byName := map[string]Layer{}

	for _, l := range p.Layers {
		byName[strings.TrimPrefix(l.Name, Zoomstack+"_")] = l
		tables[l.Table] = true

		if l.Table == "" || l.Source != "*.gpkg" || l.IDField != "id" {
			t.Errorf("%s: table %q source %q id %q, want a GeoPackage table by id", l.Name, l.Table, l.Source, l.IDField)
		}

		if l.Dissolve && (!l.Coarse || (l.Storage != Areas && l.Storage != Lines)) {
			t.Errorf("%s dissolves, but is not coarse areas or lines", l.Name)
		}

		// every layer kept in 100 km squares but national parks and the
		// full boundaries is simplified: they are drawn zoomed out alone
		if l.Coarse && l.Simplify == 0 && !strings.HasSuffix(l.Name, "_national_parks") && !strings.HasSuffix(l.Name, "_boundaries") {
			t.Errorf("%s is kept in 100 km squares but not simplified", l.Name)
		}
	}

	// every one of the GeoPackage's 21 tables is read
	if len(tables) != 21 {
		t.Errorf("%d tables read, want 21", len(tables))
	}

	for name, want := range map[string]struct {
		storage          Storage
		coarse, dissolve bool
	}{
		"land":                  {Areas, false, false},
		"land_low":              {Areas, true, true},
		"roads_national_low":    {Lines, true, true},
		"boundaries_low":        {Lines, true, false},
		"roads_local":           {Lines, false, false},
		"surfacewater_national": {Areas, true, false},
		"woodland_local":        {Areas, false, false},
		"names_major":           {Whole, false, false},
		"local_buildings":       {Whole, false, false},
		"boundaries":            {Lines, true, false},
	} {
		l, ok := byName[name]
		if !ok {
			t.Errorf("no layer %s", name)

			continue
		}

		if l.Storage != want.storage || l.Coarse != want.coarse || l.Dissolve != want.dissolve {
			t.Errorf("%s: storage %v coarse %v dissolve %v, want %+v", name, l.Storage, l.Coarse, l.Dissolve, want)
		}
	}

	if byName["land_low"].Simplify <= 0 || byName["roads_national_low"].Simplify <= 0 || byName["roads_national"].Simplify != 0 || byName["boundaries"].Simplify != 0 {
		t.Error("the low zoom copies are simplified, the detailed layers not")
	}

	// a table split by class takes each of its rows once
	if !strings.HasPrefix(byName["names"].Where, "NOT ") || strings.TrimPrefix(byName["names"].Where, "NOT ") != byName["names_major"].Where {
		t.Errorf("names %q and names_major %q do not split the table", byName["names"].Where, byName["names_major"].Where)
	}
}

// Greenspace's sites are stored as outlines and filled pieces with their
// function, and its entrances whole with their type; Built Up Areas' areas as
// outlines and filled pieces with their name.
func TestGreenspaceAndBuiltUpAreas(t *testing.T) {
	for _, tt := range []struct {
		id, product string
		layers      map[string]Storage
		table       map[string]string
		fields      map[string][]string
	}{
		{
			OpenGreenspace, "OpenGreenspace",
			map[string]Storage{"opengreenspace_site": Lines, "opengreenspace_site_polygon": Areas, "opengreenspace_access_point": Whole},
			map[string]string{"opengreenspace_site": "greenspace_site", "opengreenspace_site_polygon": "greenspace_site", "opengreenspace_access_point": "access_point"},
			map[string][]string{"opengreenspace_site": {"SITE_FUNCTION", fieldName1}, "opengreenspace_site_polygon": {"SITE_FUNCTION", fieldName1}, "opengreenspace_access_point": {"ACCESS_TYPE", "SITE"}},
		},
		{
			BuiltUpAreas, "BuiltUpAreas",
			map[string]Storage{
				"builtupareas_built_up_area": Lines, "builtupareas_built_up_area_polygon": Areas,
				"builtupareas_built_up_area_low": Lines, "builtupareas_built_up_area_low_polygon": Areas,
			},
			map[string]string{
				"builtupareas_built_up_area": "os_open_built_up_areas", "builtupareas_built_up_area_polygon": "os_open_built_up_areas",
				"builtupareas_built_up_area_low": "os_open_built_up_areas", "builtupareas_built_up_area_low_polygon": "os_open_built_up_areas",
			},
			map[string][]string{
				"builtupareas_built_up_area": {fieldName1, "AREA_HA"}, "builtupareas_built_up_area_polygon": {fieldName1, "AREA_HA"},
				"builtupareas_built_up_area_low": {fieldName1, "AREA_HA"}, "builtupareas_built_up_area_low_polygon": {fieldName1, "AREA_HA"},
			},
		},
	} {
		p, ok := Get(tt.id)
		if !ok {
			t.Fatalf("no %s product", tt.id)
		}

		if p.Download.Product != tt.product || p.Download.Format != "GeoPackage" || p.Download.Area != "GB" {
			t.Errorf("%s download %+v, want %s's GB GeoPackage", tt.id, p.Download, tt.product)
		}

		if len(p.Layers) != len(tt.layers) {
			t.Errorf("%s has %d layers, want %d", tt.id, len(p.Layers), len(tt.layers))
		}

		for _, l := range p.Layers {
			want, ok := tt.layers[l.Name]
			if !ok {
				t.Errorf("%s: unexpected layer %s", tt.id, l.Name)
				continue
			}

			// only the zoomed-out copies are kept in 100 km squares, simplified
			low := strings.Contains(l.Name, "_low")
			if l.Storage != want || l.Table != tt.table[l.Name] || l.Source != "*.gpkg" || l.Coarse != low || (l.Simplify > 0) != low {
				t.Errorf("%s: storage %v table %q source %q coarse %v simplify %v, want %v from %q in the GeoPackage, coarse and simplified only if low",
					l.Name, l.Storage, l.Table, l.Source, l.Coarse, l.Simplify, want, tt.table[l.Name])
			}

			if !slices.Equal(l.Fields, tt.fields[l.Name]) {
				t.Errorf("%s: fields %v, want %v", l.Name, l.Fields, tt.fields[l.Name])
			}

			for _, f := range l.Fields {
				if l.Map[f] == "" {
					t.Errorf("%s: field %s has no source column", l.Name, f)
				}
			}
		}
	}

	if m := all[OpenGreenspace].Layers[0].Map; m["SITE_FUNCTION"] != "function" || m[fieldName1] != "distinctive_name_1" {
		t.Errorf("site columns read from %v", m)
	}
}

// No column is named after a word MySQL takes as a keyword in INSERT and
// SELECT column lists, as FUNCTION is: the importer and the tile server name
// columns unquoted.
func TestNoKeywordColumns(t *testing.T) {
	keywords := map[string]bool{"FUNCTION": true, "RANK": true, "ORDER": true, "GROUP": true, "KEY": true, "RANGE": true, "CONDITION": true, "TABLE": true, "INDEX": true}

	for _, p := range all {
		for _, l := range p.Layers {
			for _, c := range l.Columns() {
				if keywords[c] {
					t.Errorf("%s: column %s is a MySQL keyword", l.Name, c)
				}
			}
		}
	}
}
