package importer

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/db-tech-uk/go-logger/logger"
	"github.com/db-tech-uk/go-nationalgrid"
	"github.com/db-tech-uk/go-shpconvert/shpconvert"
	"github.com/db-tech-uk/shapefile"
	"github.com/twpayne/go-geos"

	"go-uk-maps-import/products"
	"go-uk-maps-import/rates"
)

// ErrLayerFile is wrapped by the error for a layer whose shapefile is missing.
var ErrLayerFile = errors.New("layer shapefile missing")

const (
	// clipMargin enlarges each clipping rectangle, in metres: a line lying
	// exactly on a rectangle's edge, as a boundary along a grid line does,
	// is dropped by clipping to the rectangle itself, so it is clipped to a
	// slightly larger one and kept in the squares on both sides.
	clipMargin = 0.001

	// minPiece is the shortest line piece kept, in metres: shorter ones are
	// the stubs the margin leaves where a line crosses an edge.
	minPiece = 0.01
)

// ImportProduct imports a vector product's layers from folder, where its
// download was unpacked. District is imported by Run, as before.
func ImportProduct(config Config, p products.Product, folder string) ([]rates.RateInfo, error) {
	var info []rates.RateInfo

	for _, l := range p.Layers {
		ri, err := importLayer(config, l, filepath.Join(folder, filepath.FromSlash(l.Source)))
		if err != nil {
			return info, fmt.Errorf("%v layer %v: %w", p.ID, l.Name, err)
		}

		info = append(info, ri)
	}

	return info, nil
}

// importLayer imports one layer, storing its features as the layer says.
func importLayer(config Config, l products.Layer, path string) (rates.RateInfo, error) {
	if _, err := os.Stat(path); err != nil {
		return rates.RateInfo{}, fmt.Errorf("%w: %v (run with -download?)", ErrLayerFile, path)
	}

	start := time.Now()

	var r *shapefile.Reader

	var records uint32
	if config.LowMemory {
		records, r = shapefile.ReadShapeFile(path)
	} else {
		records, r = shapefile.ReadShapeFileToMemory(path)
	}

	logger.Log(logger.LVL_APP, fmt.Sprintf("Importing %v [%v records] from %v", l.Name, records, filepath.Base(path)))

	ctx := geos.NewContext()
	rows := map[string]int{}
	key := l.Name // the batched inserts' key
	ids := map[string]bool{}

	n := 0

	for ; ; n++ {
		rec, err := r.Next()
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return rates.RateInfo{}, fmt.Errorf("%v record %d: %w", path, n+1, err)
		}

		row := layerRow(l, getInsert(rec, r.Fields()), n)
		row["ID"] = uniqueID(ids, fmt.Sprint(row["ID"]), n)

		wkb, err := shpconvert.ShpToWKB(rec.Shape)
		if err != nil {
			return rates.RateInfo{}, fmt.Errorf("%v record %d: %w", path, n+1, err)
		}

		g, err := ctx.NewGeomFromWKB(wkb)
		if err != nil {
			return rates.RateInfo{}, fmt.Errorf("%v record %d: %w", path, n+1, err)
		}

		var made map[string]int

		switch l.Storage {
		case products.Whole:
			made = importDirect(ctx, importAction{insert: row, shape: rec.Shape}, l.Name, key).rowsGenerated
		case products.Polygons:
			made = addPolygonRows(key, l.Name, row, g, wkb)
		case products.Lines:
			made = addLineRows(key, l.Name, row, g)
		}

		for sq, c := range made {
			rows[sq] += c
		}

		if (n+1)%chunkSize == 0 {
			runInserts(config.DB.StorageEngine, key)
		}
	}

	runInserts(config.DB.StorageEngine, key)

	total := 0
	for _, c := range rows {
		total += c
	}

	took := time.Since(start)
	logger.Log(logger.LVL_APP, fmt.Sprintf("Imported %v: %d records as %d rows in %v", l.Name, n, total, took.Round(time.Second)))

	return rates.RateInfo{ShapeFile: l.Name, Records: n, Rows: rows, Duration: took}, nil
}

// layerRow is a record's columns: its id, and each of the layer's fields
// from the source field mapped to it, or NULL.
func layerRow(l products.Layer, attrs insert, n int) insert {
	row := insert{}

	id := strconv.Itoa(n + 1)
	if v, ok := attrs[l.IDField].(string); ok && l.IDField != "" && strings.TrimSpace(v) != "" {
		id = strings.TrimSpace(v)
	}

	row["ID"] = id

	for _, f := range l.Fields {
		row[f] = nil

		if src, ok := l.Map[f]; ok {
			if v, ok := attrs[src]; ok {
				row[f] = v
			}
		}
	}

	return row
}

// uniqueID is a feature's id, made unique within its layer: a source id seen
// before gets the record number added. Source ids repeat in places, such as
// Boundary-Line's unparished areas, all POLYGON_ID 0, and its high water
// lines' LINK_IDs; rows sharing an id would overwrite each other.
func uniqueID(seen map[string]bool, id string, n int) string {
	if seen[id] {
		id = fmt.Sprintf("%s.%d", id, n+1)
	}

	seen[id] = true

	return id
}

// addPolygonRows stores a feature's whole geometry once in each 100 km square
// its bounding box touches.
func addPolygonRows(key, layer string, row insert, g *geos.Geom, wkb []byte) map[string]int {
	made := map[string]int{}
	batch := loadBatchInserts(key)

	for square := range nationalgrid.GetSubSquares(g.Bounds()) {
		r := clone(row)
		r["GRIDREF"] = products.WholeSquare
		r["ogc_geom"] = wkb

		k := layer + "." + square
		batch[k] = append(batch[k], r)
		made[square]++
	}

	saveBatchInserts(key, batch)

	return made
}

// addLineRows stores a feature's outline, or a line feature itself, clipped to
// each 10 km sub-square it crosses: a row per line piece, whose id is the
// feature's id, the square and sub-square, and the piece's number there.
func addLineRows(key, layer string, row insert, g *geos.Geom) map[string]int {
	made := map[string]int{}
	batch := loadBatchInserts(key)

	outline := g
	if t := g.TypeID(); t == geos.TypeIDPolygon || t == geos.TypeIDMultiPolygon {
		outline = g.Boundary()
	}

	for square, subs := range nationalgrid.GetSubSquares(outline.Bounds()) {
		minX, minY, ok := squareOrigin(square)
		if !ok {
			continue
		}

		// clip to the square first, so each sub-square clips a smaller piece
		inSquare := clip(outline, minX, minY, nationalgrid.SquareSize)
		if inSquare == nil || inSquare.IsEmpty() {
			continue
		}

		for _, sub := range subs {
			sx := minX + float64(sub/10)*nationalgrid.SubSquareSize
			sy := minY + float64(sub%10)*nationalgrid.SubSquareSize

			piece := clip(inSquare, sx, sy, nationalgrid.SubSquareSize)
			if piece == nil {
				continue
			}

			for i, line := range lineParts(piece) {
				r := clone(row)
				r["ID"] = fmt.Sprintf("%v.%s%02d.%d", row["ID"], strings.ToUpper(square), sub, i)
				r["GRIDREF"] = sub
				r["ogc_geom"] = line.ToWKB()

				k := layer + "." + square
				batch[k] = append(batch[k], r)
				made[square]++
			}
		}
	}

	saveBatchInserts(key, batch)

	return made
}

// clip is g within the square of size metres at (x, y), and clipMargin
// beyond.
func clip(g *geos.Geom, x, y, size float64) *geos.Geom {
	return g.ClipByRect(x-clipMargin, y-clipMargin, x+size+clipMargin, y+size+clipMargin)
}

// squareOrigin is a 100 km square's south-west corner, from its lower case
// letters.
func squareOrigin(square string) (float64, float64, bool) {
	c, ok := nationalgrid.NationalGridSquares[strings.ToUpper(square)]
	if !ok || len(c) < 2 {
		return 0, 0, false
	}

	return c[0] * nationalgrid.SquareSize, c[1] * nationalgrid.SquareSize, true
}

// lineParts is the lines of g at least minPiece long: points and stubs left
// where a line only touches or just crosses a clipping edge are dropped.
func lineParts(g *geos.Geom) []*geos.Geom {
	if g.IsEmpty() {
		return nil
	}

	t := g.TypeID()

	if t == geos.TypeIDLineString {
		if g.Length() >= minPiece {
			return []*geos.Geom{g}
		}

		return nil
	}

	if t != geos.TypeIDMultiLineString && t != geos.TypeIDGeometryCollection {
		return nil // points, where a line only touches a clipping edge
	}

	var out []*geos.Geom
	for i := range g.NumGeometries() {
		out = append(out, lineParts(g.Geometry(i))...)
	}

	return out
}

func clone(row insert) insert {
	r := make(insert, len(row)+2)
	for k, v := range row {
		r[k] = v
	}

	return r
}
