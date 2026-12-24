package geopackage

import (
	"database/sql"
	"encoding/binary"
	"errors"
	"math"
	"path/filepath"
	"reflect"
	"testing"
)

// pointWKB is a little-endian WKB point.
func pointWKB(x, y float64) []byte {
	b := []byte{1, 1, 0, 0, 0}
	b = binary.LittleEndian.AppendUint64(b, math.Float64bits(x))

	return binary.LittleEndian.AppendUint64(b, math.Float64bits(y))
}

// gpkgGeometry wraps WKB in a GeoPackage header: little endian, with an XY
// envelope (32 bytes) if envelope, marked empty if empty.
func gpkgGeometry(srs int32, wkb []byte, envelope, empty bool) []byte {
	flags := byte(0x01)
	if envelope {
		flags |= 1 << 1
	}

	if empty {
		flags |= 0x10
	}

	b := []byte{'G', 'P', 0, flags}
	b = binary.LittleEndian.AppendUint32(b, uint32(srs)) //nolint:gosec // test SRS ids are small

	if envelope {
		b = append(b, make([]byte, 32)...)
	}

	return append(b, wkb...)
}

// makeGeoPackage writes a GeoPackage with one feature table, "places", in
// srs, and returns its path.
func makeGeoPackage(t *testing.T, srs int32) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "test.gpkg")

	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	for _, q := range []string{
		"CREATE TABLE gpkg_contents (table_name TEXT PRIMARY KEY, data_type TEXT)",
		"CREATE TABLE gpkg_geometry_columns (table_name TEXT, column_name TEXT, srs_id INTEGER)",
		"CREATE TABLE places (fid INTEGER PRIMARY KEY, name TEXT, type TEXT, geom BLOB)",
		"CREATE TABLE notes (id INTEGER)",
		"INSERT INTO gpkg_contents VALUES ('places', 'features'), ('notes', 'attributes')",
	} {
		if _, err := db.ExecContext(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := db.ExecContext(t.Context(), "INSERT INTO gpkg_geometry_columns VALUES ('places', 'geom', ?)", srs); err != nil {
		t.Fatal(err)
	}

	for _, r := range []struct {
		name, typ string
		geom      []byte
	}{
		{"Rochdale", "Town", gpkgGeometry(srs, pointWKB(389000, 413000), true, false)},
		{"Littleborough", "Village", gpkgGeometry(srs, pointWKB(393700, 416300), false, false)},
		{"Nowhere", "Village", gpkgGeometry(srs, pointWKB(0, 0), false, true)},
	} {
		if _, err := db.ExecContext(t.Context(), "INSERT INTO places (name, type, geom) VALUES (?, ?, ?)", r.name, r.typ, r.geom); err != nil {
			t.Fatal(err)
		}
	}

	return path
}

func TestReadTable(t *testing.T) {
	f, err := Open(makeGeoPackage(t, BritishNationalGrid))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	tables, err := f.Tables()
	if err != nil || !reflect.DeepEqual(tables, []string{"places"}) {
		t.Fatalf("tables %v (%v), want the feature table alone", tables, err)
	}

	tb, err := f.Table("places")
	if err != nil {
		t.Fatal(err)
	}

	if tb.Geometry != "geom" || !reflect.DeepEqual(tb.Columns, []string{"fid", "name", "type"}) {
		t.Fatalf("geometry %q columns %v", tb.Geometry, tb.Columns)
	}

	var names []string

	var wkbs [][]byte

	err = tb.Each("", func(attrs map[string]any, wkb []byte) error {
		names = append(names, attrs["name"].(string)) //nolint:forcetypeassert // the test's own column
		wkbs = append(wkbs, wkb)

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// the empty geometry is skipped; the envelope is not part of the WKB
	if !reflect.DeepEqual(names, []string{"Rochdale", "Littleborough"}) {
		t.Errorf("features %v", names)
	}

	if !reflect.DeepEqual(wkbs[0], pointWKB(389000, 413000)) || !reflect.DeepEqual(wkbs[1], pointWKB(393700, 416300)) {
		t.Error("the WKB differs from what was stored")
	}

	var villages []string

	err = tb.Each("type = 'Village'", func(attrs map[string]any, _ []byte) error {
		villages = append(villages, attrs["name"].(string)) //nolint:forcetypeassert // the test's own column

		return nil
	})
	if err != nil || !reflect.DeepEqual(villages, []string{"Littleborough"}) {
		t.Errorf("villages %v (%v)", villages, err)
	}

	if n, err := tb.Count("type = 'Village'"); err != nil || n != 2 {
		t.Errorf("count %d (%v), want 2 rows, the empty one included", n, err)
	}
}

func TestRefusesOtherCoordinateSystems(t *testing.T) {
	f, err := Open(makeGeoPackage(t, 4326))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	if _, err := f.Table("places"); !errors.Is(err, ErrCoordinateSystem) {
		t.Errorf("WGS84 table: error %v, want ErrCoordinateSystem", err)
	}
}

func TestDecodeGeometry(t *testing.T) {
	wkb := pointWKB(1, 2)

	for _, env := range []bool{false, true} {
		got, empty, err := DecodeGeometry(gpkgGeometry(27700, wkb, env, false))
		if err != nil || empty || !reflect.DeepEqual(got, wkb) {
			t.Errorf("envelope %v: %v %v %v", env, got, empty, err)
		}
	}

	if srs, err := SRS(gpkgGeometry(27700, wkb, false, false)); err != nil || srs != 27700 {
		t.Errorf("SRS %d (%v)", srs, err)
	}

	if _, _, err := DecodeGeometry([]byte("not a geometry")); !errors.Is(err, ErrNotGeoPackage) {
		t.Errorf("bad header: %v", err)
	}
}
