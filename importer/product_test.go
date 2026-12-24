package importer

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/db-tech-uk/go-nationalgrid"
	"github.com/twpayne/go-geos"

	"go-uk-maps-import/products"
)

// rowsByTable reads back the inserts batched under key, by table.
func rowsByTable(t *testing.T, key string) map[string]batchInsert {
	t.Helper()

	b := loadBatchInserts(key)
	saveBatchInserts(key, map[string]batchInsert{}) // leave the store empty for other tests

	return b
}

func geom(t *testing.T, ctx *geos.Context, wkt string) *geos.Geom {
	t.Helper()

	g, err := ctx.NewGeomFromWKT(wkt)
	if err != nil {
		t.Fatal(err)
	}

	return g
}

// a 20 by 10 km area crossing from square SD (eastings 300 to 400 km) into
// SE.
const crossingSDSE = "POLYGON((390000 410000, 410000 410000, 410000 420000, 390000 420000, 390000 410000))"

func TestPolygonRowsPerSquare(t *testing.T) {
	ctx := geos.NewContext()
	g := geom(t, ctx, crossingSDSE)
	key := t.Name()

	made := addPolygonRows(key, "bl_county_polygon", insert{"ID": "7"}, g, g.ToWKB())
	rows := rowsByTable(t, key)

	if made["sd"] != 1 || made["se"] != 1 || len(made) != 2 {
		t.Fatalf("rows made %v, want one in each of sd and se", made)
	}

	for _, table := range []string{"bl_county_polygon.sd", "bl_county_polygon.se"} {
		if len(rows[table]) != 1 {
			t.Fatalf("%s: %d rows, want 1", table, len(rows[table]))
		}

		r := rows[table][0]
		if r["ID"] != "7" || r["GRIDREF"] != products.WholeSquare {
			t.Errorf("%s: ID %v GRIDREF %v, want 7 and the whole square", table, r["ID"], r["GRIDREF"])
		}

		whole, ok := r["ogc_geom"].([]byte)
		if !ok || !geom(t, ctx, crossingSDSE).Equals(mustWKB(t, ctx, whole)) {
			t.Errorf("%s: the geometry is not the whole polygon", table)
		}
	}
}

func mustWKB(t *testing.T, ctx *geos.Context, b []byte) *geos.Geom {
	t.Helper()

	g, err := ctx.NewGeomFromWKB(b)
	if err != nil {
		t.Fatal(err)
	}

	return g
}

// checkLineRows checks the rows batched for a feature's outline: each a line
// within its sub-square (and the clipping margin), with an id of its own, and
// together covering the whole outline.
func checkLineRows(t *testing.T, ctx *geos.Context, rows map[string]batchInsert, outline *geos.Geom) map[string]int {
	t.Helper()

	ids := map[string]bool{}
	perSquare := map[string]int{}

	var pieces []*geos.Geom

	for table, rs := range rows {
		square := table[strings.LastIndex(table, ".")+1:]

		minX, minY, ok := squareOrigin(square)
		if !ok {
			t.Fatalf("table %s is not a grid square", table)
		}

		for _, r := range rs {
			id := fmt.Sprint(r["ID"])
			if ids[id] {
				t.Errorf("id %s used twice", id)
			}

			ids[id] = true

			sub, _ := r["GRIDREF"].(int)
			if !strings.Contains(id, fmt.Sprintf(".%s%02d.", strings.ToUpper(square), sub)) {
				t.Errorf("id %s does not name square %s and sub-square %02d", id, square, sub)
			}

			b, _ := r["ogc_geom"].([]byte)
			g := mustWKB(t, ctx, b)

			if g.TypeID() != geos.TypeIDLineString {
				t.Errorf("%s is a %s, want a line", id, g.Type())
			}

			sx := minX + float64(sub/10)*nationalgrid.SubSquareSize
			sy := minY + float64(sub%10)*nationalgrid.SubSquareSize
			bb := g.Bounds()

			m := clipMargin + 1e-9
			if bb.MinX < sx-m || bb.MaxX > sx+nationalgrid.SubSquareSize+m || bb.MinY < sy-m || bb.MaxY > sy+nationalgrid.SubSquareSize+m {
				t.Errorf("%s spills out of its sub-square: %+v", id, bb)
			}

			pieces = append(pieces, g)
			perSquare[square]++
		}
	}

	if len(pieces) == 0 {
		t.Fatal("no pieces")
	}

	// nothing of the outline is missing from the pieces
	covered := ctx.NewCollection(geos.TypeIDMultiLineString, pieces).UnaryUnion()
	if missing := outline.Difference(covered.Buffer(1e-6, 4)).Length(); missing > 1e-3 {
		t.Errorf("%.3f m of the %.3f m outline is in no piece", missing, outline.Length())
	}

	return perSquare
}

func TestLineRowsClippedToSubSquares(t *testing.T) {
	ctx := geos.NewContext()
	g := geom(t, ctx, crossingSDSE)
	key := t.Name()

	made := addLineRows(key, "bl_county", insert{"ID": "7", "NAME": "Somewhere"}, g, false)
	rows := rowsByTable(t, key)

	perSquare := checkLineRows(t, ctx, rows, g.Boundary())

	// both squares hold the boundary, so a tile in either finds it
	if perSquare["sd"] == 0 || perSquare["se"] == 0 {
		t.Errorf("pieces per square %v, want some in sd and se", perSquare)
	}

	if made["sd"] != perSquare["sd"] || made["se"] != perSquare["se"] {
		t.Errorf("reported %v rows, batched %v", made, perSquare)
	}

	for _, rs := range rows {
		for _, r := range rs {
			if r["NAME"] != "Somewhere" {
				t.Fatalf("a piece lost its columns: %v", r)
			}
		}
	}
}

// A boundary lying exactly along a grid line is still stored: clipping to
// the squares on either side does not lose it.
func TestLineRowsAlongGridLines(t *testing.T) {
	ctx := geos.NewContext()

	// edges along the SD/SE line (easting 400 km) and a 10 km line (northing
	// 410 km)
	g := geom(t, ctx, "POLYGON((395000 410000, 400000 410000, 400000 415000, 395000 415000, 395000 410000))")
	key := t.Name()

	addLineRows(key, "bl_ward", insert{"ID": "9"}, g, false)
	checkLineRows(t, ctx, rowsByTable(t, key), g.Boundary())
}

// Line features, such as high water, are clipped as they are.
func TestLineRowsOfLines(t *testing.T) {
	ctx := geos.NewContext()
	g := geom(t, ctx, "LINESTRING(381000 412000, 405000 431000)")
	key := t.Name()

	addLineRows(key, "bl_high_water", insert{"ID": "3"}, g, false)
	checkLineRows(t, ctx, rowsByTable(t, key), g)
}

func TestLayerRow(t *testing.T) {
	l := products.Layer{
		Fields:  []string{"NAME", "DESCRIPTIO", "AREA_CODE", "CODE"},
		Map:     map[string]string{"NAME": "Ward", "CODE": "PD_ID"},
		IDField: "OBJECTID",
	}

	row := layerRow(l, insert{"OBJECTID": "  42 ", "Ward": "Castleton", "PD_ID": "AB1", "Other": "x"}, 6)
	want := insert{"ID": "42", "NAME": "Castleton", "DESCRIPTIO": nil, "AREA_CODE": nil, "CODE": "AB1"}

	if !reflect.DeepEqual(map[string]any(row), map[string]any(want)) {
		t.Errorf("row %v, want %v", row, want)
	}

	// without an id field, the record number
	l.IDField = ""
	if row := layerRow(l, insert{}, 6); row["ID"] != "7" {
		t.Errorf("id %v, want record 7", row["ID"])
	}
}

// Repeated source ids, as Boundary-Line has, become unique, so no row
// overwrites another; unique ones are kept as they are.
func TestUniqueID(t *testing.T) {
	seen := map[string]bool{}
	source := []string{"41542", "0", "0", "173220", "0", "173220"}
	want := []string{"41542", "0", "0.3", "173220", "0.5", "173220.6"}

	for n, id := range source {
		if got := uniqueID(seen, id, n); got != want[n] {
			t.Errorf("record %d, id %s: %s, want %s", n+1, id, got, want[n])
		}
	}
}

// A pattern finds the layer's file in every square's folder, and only that
// layer's: ??_Building.shp is not SD_ImportantBuilding.shp.
func TestLayerFilesInEverySquare(t *testing.T) {
	dir := t.TempDir()

	for _, f := range []string{
		"OS OpenMap Local (ESRI Shape File) SE/data/SE_Building.shp",
		"OS OpenMap Local (ESRI Shape File) SD/data/SD_Building.shp",
		"OS OpenMap Local (ESRI Shape File) SD/data/SD_Building.dbf",
		"OS OpenMap Local (ESRI Shape File) SD/data/SD_ImportantBuilding.shp",
	} {
		p := filepath.Join(dir, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	got, err := layerFiles(dir, products.Layer{Source: "??_Building.shp"})
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		filepath.Join(dir, "OS OpenMap Local (ESRI Shape File) SD", "data", "SD_Building.shp"),
		filepath.Join(dir, "OS OpenMap Local (ESRI Shape File) SE", "data", "SE_Building.shp"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("files %v, want %v", got, want)
	}

	if _, err := layerFiles(dir, products.Layer{Source: "??_Woodland.shp"}); !errors.Is(err, ErrLayerFile) {
		t.Errorf("no woodland files: error %v, want ErrLayerFile", err)
	}

	if _, err := layerFiles(filepath.Join(dir, "missing"), products.Layer{Source: "??_Building.shp"}); !errors.Is(err, ErrLayerFile) {
		t.Errorf("no download folder: error %v, want ErrLayerFile", err)
	}
}

// A single Source is found by its path, as before.
func TestLayerFilesByPath(t *testing.T) {
	got, err := layerFiles("testdata", products.Layer{Source: "SD_MotorwayJunction.shp"})
	if err != nil || len(got) != 1 || got[0] != filepath.Join("testdata", "SD_MotorwayJunction.shp") {
		t.Errorf("files %v, error %v; want the one file", got, err)
	}
}

// An area is stored as its pieces in each sub-square it covers, which
// together make the whole area; sub-squares it does not reach get none.
func TestAreaRowsCoverTheArea(t *testing.T) {
	ctx := geos.NewContext()
	// an L shape across squares SD and SE, missing the sub-square SE01's
	// corner
	area := geom(t, ctx, "POLYGON((395000 405000, 412000 405000, 412000 408000, 398000 408000, 398000 415000, 395000 415000, 395000 405000))")
	key := t.Name()

	made := addAreaRows(key, "zs_woodland", insert{"ID": "w1"}, area, false)
	rows := rowsByTable(t, key)

	if made["sd"] == 0 || made["se"] == 0 {
		t.Fatalf("rows made %v, want rows in sd and se", made)
	}

	var pieces []*geos.Geom

	for table, rs := range rows {
		for _, r := range rs {
			g := mustWKB(t, ctx, r["ogc_geom"].([]byte)) //nolint:forcetypeassert // set by addAreaRows
			if g.TypeID() != geos.TypeIDPolygon && g.TypeID() != geos.TypeIDMultiPolygon {
				t.Errorf("%s %v: a %v, want an area", table, r["ID"], g.TypeID())
			}

			sub := r["GRIDREF"].(int)                                   //nolint:forcetypeassert // set by addAreaRows
			if !strings.HasPrefix(r["ID"].(string), "w1.") || sub < 0 { //nolint:forcetypeassert // set by addAreaRows
				t.Errorf("%s: id %v gridref %v", table, r["ID"], sub)
			}

			pieces = append(pieces, g)
		}
	}

	whole := collect(geos.TypeIDGeometryCollection, pieces).UnaryUnion()
	if d := whole.SymDifference(area).Area(); d > 1 {
		t.Errorf("the pieces differ from the area by %.1f m2", d)
	}

	// 3 km wide pieces in 10 km sub-squares: 2 in sd (sub 90, 91) and 2 in se (00, 10)
	if got := made["sd"] + made["se"]; got != 4 {
		t.Errorf("%d pieces, want 4: %v", got, made)
	}
}

// A coarse area is stored as one piece per 100 km square.
func TestCoarseAreaRows(t *testing.T) {
	ctx := geos.NewContext()
	key := t.Name()

	made := addAreaRows(key, "zs_parks", insert{"ID": "p"}, geom(t, ctx, crossingSDSE), true)
	rows := rowsByTable(t, key)

	if made["sd"] != 1 || made["se"] != 1 || len(made) != 2 {
		t.Fatalf("rows made %v, want one in each of sd and se", made)
	}

	for table, rs := range rows {
		if rs[0]["GRIDREF"] != products.WholeSquare || !strings.HasPrefix(rs[0]["ID"].(string), "p.S") { //nolint:forcetypeassert // set by addAreaRows
			t.Errorf("%s: id %v gridref %v, want the whole square", table, rs[0]["ID"], rs[0]["GRIDREF"])
		}
	}
}

// Coarse lines are clipped to 100 km squares, not sub-squares.
func TestCoarseLineRows(t *testing.T) {
	ctx := geos.NewContext()
	key := t.Name()

	made := addLineRows(key, "zs_roads", insert{"ID": "m6"}, geom(t, ctx, "LINESTRING(380000 405000, 420000 425000)"), true)
	rows := rowsByTable(t, key)

	if made["sd"] != 1 || made["se"] != 1 {
		t.Fatalf("rows made %v, want one piece in each square", made)
	}

	for table, rs := range rows {
		if rs[0]["GRIDREF"] != products.WholeSquare {
			t.Errorf("%s: gridref %v, want the whole square", table, rs[0]["GRIDREF"])
		}
	}
}

// Dissolving joins every area's piece in a square into one area per square.
func TestDissolvedRows(t *testing.T) {
	ctx := geos.NewContext()
	groups := map[string]*dissolveGroup{}
	l := products.Layer{Name: "zs_land_low", Storage: products.Areas, Coarse: true, Dissolve: true, Simplify: 10}

	// two touching areas in sd, one crossing into se
	addSquarePieces(groups, l, insert{}, geom(t, ctx, "POLYGON((350000 410000, 360000 410000, 360000 420000, 350000 420000, 350000 410000))"))
	addSquarePieces(groups, l, insert{}, geom(t, ctx, "POLYGON((360000 410000, 370000 410000, 370000 420000, 360000 420000, 360000 410000))"))
	addSquarePieces(groups, l, insert{}, geom(t, ctx, crossingSDSE))

	key := t.Name()

	made := addDissolvedRows(key, l, groups)
	rows := rowsByTable(t, key)

	if made["sd"] != 1 || made["se"] != 1 || len(made) != 2 {
		t.Fatalf("rows made %v, want one per square", made)
	}

	sd := rows["zs_land_low.sd"][0]
	if sd["ID"] != "SD.0" || sd["GRIDREF"] != products.WholeSquare {
		t.Errorf("sd row id %v gridref %v", sd["ID"], sd["GRIDREF"])
	}

	g := mustWKB(t, ctx, sd["ogc_geom"].([]byte)) //nolint:forcetypeassert // set by addDissolvedRows
	if want := 2e8 + 1e8; math.Abs(g.Area()-want) > 1 {
		t.Errorf("sd area %.0f m2, want %.0f: the touching areas joined and the crossing one's sd part", g.Area(), want)
	}
}

// Dissolved lines are merged end to end, a row per square and set of
// values, keeping the values.
func TestDissolvedLines(t *testing.T) {
	ctx := geos.NewContext()
	groups := map[string]*dissolveGroup{}
	l := products.Layer{Name: "zs_roads_low", Storage: products.Lines, Coarse: true, Dissolve: true, Fields: []string{"TYPE", "NUMBER"}}

	// the M62 in two pieces meeting end to end, and an A road beside it
	addSquarePieces(groups, l, insert{"TYPE": "Motorway", "NUMBER": "M62"}, geom(t, ctx, "LINESTRING(380000 410000, 385000 411000)"))
	addSquarePieces(groups, l, insert{"TYPE": "Motorway", "NUMBER": "M62"}, geom(t, ctx, "LINESTRING(385000 411000, 390000 413000)"))
	addSquarePieces(groups, l, insert{"TYPE": "Primary", "NUMBER": "A627(M)"}, geom(t, ctx, "LINESTRING(386000 412000, 389000 415000)"))

	key := t.Name()

	made := addDissolvedRows(key, l, groups)
	rows := rowsByTable(t, key)["zs_roads_low.sd"]

	if made["sd"] != 2 || len(rows) != 2 {
		t.Fatalf("rows %v, want one per road", made)
	}

	for _, r := range rows {
		g := mustWKB(t, ctx, r["ogc_geom"].([]byte)) //nolint:forcetypeassert // set by addDissolvedRows

		switch r["NUMBER"] {
		case "M62":
			if r["TYPE"] != "Motorway" || g.NumGeometries() != 1 || math.Abs(g.Length()-(math.Hypot(5000, 1000)+math.Hypot(5000, 2000))) > 0.01 {
				t.Errorf("M62: type %v, %d lines, %.1f m long, want one merged line", r["TYPE"], g.NumGeometries(), g.Length())
			}
		case "A627(M)":
			if r["TYPE"] != "Primary" {
				t.Errorf("A627(M): type %v", r["TYPE"])
			}
		default:
			t.Errorf("unexpected row %v", r)
		}
	}
}
