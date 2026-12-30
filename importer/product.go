package importer

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/db-tech-uk/go-logger/logger"
	"github.com/db-tech-uk/go-nationalgrid"
	"github.com/db-tech-uk/go-shpconvert/shpconvert"
	"github.com/db-tech-uk/shapefile"
	"github.com/twpayne/go-geos"

	"go-uk-maps-import/database/types"
	"go-uk-maps-import/geopackage"
	"go-uk-maps-import/products"
	"go-uk-maps-import/rates"
)

// ErrLayerFile is wrapped by the error for a layer whose shapefile is missing.
var ErrLayerFile = errors.New("layer shapefile missing")

// ErrStorage is wrapped by the error for a layer stored in a way its source
// cannot be.
var ErrStorage = errors.New("storage not possible for this source")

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
		paths, err := layerFiles(folder, l)
		if err != nil {
			return info, fmt.Errorf("%v layer %v: %w", p.ID, l.Name, err)
		}

		ri, err := importLayer(config, l, paths)
		if err != nil {
			return info, fmt.Errorf("%v layer %v: %w", p.ID, l.Name, err)
		}

		info = append(info, ri)
	}

	return info, nil
}

// layerFiles is the shapefiles a layer is imported from: its Source, or, for
// a pattern, every file in folder whose name matches it, in name order.
func layerFiles(folder string, l products.Layer) ([]string, error) {
	if !l.IsPattern() {
		path := filepath.Join(folder, filepath.FromSlash(l.Source))
		if _, err := os.Stat(path); err != nil {
			return nil, fmt.Errorf("%w: %v (run with -download?)", ErrLayerFile, path)
		}

		return []string{path}, nil
	}

	var paths []string

	err := filepath.WalkDir(folder, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if ok, _ := filepath.Match(l.Source, d.Name()); ok && !d.IsDir() {
			paths = append(paths, path)
		}

		return nil
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}

	if len(paths) == 0 {
		return nil, fmt.Errorf("%w: no %v in %v (run with -download?)", ErrLayerFile, l.Source, folder)
	}

	sort.Strings(paths)

	return paths, nil
}

// importLayer imports one layer from its shapefiles, storing its features as
// the layer says.
func importLayer(config Config, l products.Layer, paths []string) (rates.RateInfo, error) {
	start := time.Now()
	rows := map[string]int{}
	records := 0

	for _, path := range paths {
		importFile := importLayerFile
		if l.Table != "" {
			importFile = importGeoPackageLayer
		}

		n, err := importFile(config, l, path, rows)
		if err != nil {
			return rates.RateInfo{}, err
		}

		records += n
	}

	total := 0
	for _, c := range rows {
		total += c
	}

	took := time.Since(start)

	files := ""
	if len(paths) > 1 {
		files = fmt.Sprintf(" from %d files", len(paths))
	}

	logger.Log(logger.LVL_APP, fmt.Sprintf("Imported %v%v: %d records as %d rows in %v", l.Name, files, records, total, took.Round(time.Second)))

	return rates.RateInfo{ShapeFile: l.Name, Records: records, Rows: rows, Duration: took}, nil
}

// importLayerFile imports one shapefile of a layer, adding the rows it makes
// to rows, by square, and returning its number of records. Ids are made
// unique within the file: a product per 100 km square repeats a feature
// crossing a square's edge, whole, in both squares' files, and those must
// stay one row.
func importLayerFile(config Config, l products.Layer, path string, rows map[string]int) (int, error) {
	var r *shapefile.Reader

	var records uint32
	if config.LowMemory {
		records, r = shapefile.ReadShapeFile(path)
	} else {
		records, r = shapefile.ReadShapeFileToMemory(path)
	}

	logger.Log(logger.LVL_APP, fmt.Sprintf("Importing %v [%v records] from %v", l.Name, records, filepath.Base(path)))

	ctx := geos.NewContext()
	key := l.Name // the batched inserts' key
	ids := map[string]bool{}

	n := 0

	for ; ; n++ {
		rec, err := r.Next()
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return n, fmt.Errorf("%v record %d: %w", path, n+1, err)
		}

		row := layerRow(l, getInsert(rec, r.Fields()), n)
		row["ID"] = uniqueID(ids, fmt.Sprint(row["ID"]), n)

		wkb, err := shpconvert.ShpToWKB(rec.Shape)
		if err != nil {
			return n, fmt.Errorf("%v record %d: %w", path, n+1, err)
		}

		g, err := ctx.NewGeomFromWKB(wkb)
		if err != nil {
			return n, fmt.Errorf("%v record %d: %w", path, n+1, err)
		}

		var made map[string]int

		switch l.Storage {
		case products.Whole:
			made = importDirect(ctx, importAction{insert: row, shape: rec.Shape}, l.Name, key).rowsGenerated
		case products.Polygons:
			made = addPolygonRows(key, l.Name, row, g, wkb)
		case products.Lines:
			made = addLineRows(key, l.Name, row, g, l.Coarse)
		case products.Areas:
			made = addAreaRows(key, l.Name, row, g, l.Coarse)
		case products.Single, products.Words:
			return n, fmt.Errorf("%w: %v is a search index, read from a GeoPackage", ErrStorage, l.Name)
		}

		for sq, c := range made {
			rows[sq] += c
		}

		if (n+1)%chunkSize == 0 {
			runInserts(config.DB.StorageEngine, key)
		}
	}

	runInserts(config.DB.StorageEngine, key)

	return n, nil
}

// importGeoPackageLayer imports a layer from its GeoPackage table, adding the
// rows it makes to rows, by square, and returning its number of features.
func importGeoPackageLayer(config Config, l products.Layer, path string, rows map[string]int) (int, error) {
	f, err := geopackage.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	t, err := f.Table(l.Table)
	if err != nil {
		return 0, err
	}

	total, err := t.Count(l.Where)
	if err != nil {
		return 0, err
	}

	logger.Log(logger.LVL_APP, fmt.Sprintf("Importing %v [%v features] from %v table %v", l.Name, total, filepath.Base(path), l.Table))

	ctx := geos.NewContext()
	key := l.Name // the batched inserts' key
	ids := map[string]bool{}
	n := 0

	// dissolved layers: each square's pieces, by their columns' values,
	// joined when the table is read
	var dissolved map[string]*dissolveGroup
	if l.Dissolve {
		dissolved = map[string]*dissolveGroup{}
	}

	err = t.Each(l.Where, func(attrs map[string]any, wkb []byte) error {
		row := layerRow(l, attrs, n)
		row["ID"] = uniqueID(ids, fmt.Sprint(row["ID"]), n)

		// a search index's rows need no geometry work: the feature's point
		// is stored as it is
		switch l.Storage {
		case products.Single:
			products.NameRow(row)
			rows[types.SingleSquare] += addSingleRows(key, l.Name, []insert{row}, wkb)
			n++

			return flushEvery(config, key, n)
		case products.Words:
			var words []insert
			for i, w := range products.WordRows(fmt.Sprint(row["ID"]), attrs) {
				r := insert(w)
				r["ID"] = fmt.Sprintf("%v.%d", row["ID"], i)
				words = append(words, r)
			}

			rows[types.SingleSquare] += addSingleRows(key, l.Name, words, wkb)
			n++

			return flushEvery(config, key, n)
		case products.Whole, products.Lines, products.Polygons, products.Areas:
		}

		g, err := ctx.NewGeomFromWKB(wkb)
		if err != nil {
			return fmt.Errorf("%v feature %d: %w", l.Table, n+1, err)
		}

		n++

		if dissolved != nil {
			addSquarePieces(dissolved, l, row, g)

			return nil
		}

		if l.Simplify > 0 {
			g = g.TopologyPreserveSimplify(l.Simplify)
		}

		// stored as 2D WKB, whatever the GeoPackage holds
		flat := g.ToWKB()

		var made map[string]int

		switch l.Storage {
		case products.Whole:
			made = addWholeRows(key, l.Name, row, g, flat)
		case products.Polygons:
			made = addPolygonRows(key, l.Name, row, g, flat)
		case products.Lines:
			made = addLineRows(key, l.Name, row, g, l.Coarse)
		case products.Areas:
			made = addAreaRows(key, l.Name, row, g, l.Coarse)
		case products.Single, products.Words: // stored above
		}

		for sq, c := range made {
			rows[sq] += c
		}

		if n%chunkSize == 0 {
			runInserts(config.DB.StorageEngine, key)
		}

		return nil
	})
	if err != nil {
		return n, err
	}

	for sq, c := range addDissolvedRows(key, l, dissolved) {
		rows[sq] += c
	}

	runInserts(config.DB.StorageEngine, key)

	return n, nil
}

// flushEvery runs the batched inserts every chunkSize features.
func flushEvery(config Config, key string, n int) error {
	if n%chunkSize == 0 {
		runInserts(config.DB.StorageEngine, key)
	}

	return nil
}

// addSingleRows stores rows in a layer's one table (types.SingleSquare), each
// with the feature's point as its geometry.
func addSingleRows(key, layer string, rows []insert, wkb []byte) int {
	batch := loadBatchInserts(key)
	k := layer + "." + strings.ToLower(types.SingleSquare)

	for _, r := range rows {
		r["GRIDREF"] = products.WholeSquare
		r["ogc_geom"] = wkb
		batch[k] = append(batch[k], r)
	}

	saveBatchInserts(key, batch)

	return len(rows)
}

// dissolveGroup is the pieces, in one 100 km square, of the features with
// the same values in a dissolved layer's columns.
type dissolveGroup struct {
	square string
	values insert
	pieces []*geos.Geom
}

// addSquarePieces adds a feature's piece in each 100 km square it reaches to
// its group, by square and the feature's values: an area's piece, or a
// line's.
func addSquarePieces(groups map[string]*dissolveGroup, l products.Layer, row insert, g *geos.Geom) {
	area := l.Storage == products.Areas
	if area && !g.IsValid() {
		g = g.MakeValid()
	}

	values := insert{}
	name := ""

	for _, f := range l.Fields {
		values[f] = row[f]
		name += fmt.Sprintf("|%v", row[f])
	}

	for square := range nationalgrid.GetSubSquares(g.Bounds()) {
		minX, minY, ok := squareOrigin(square)
		if !ok {
			continue
		}

		var piece *geos.Geom
		if area {
			piece = polygonal(g.ClipByRect(minX, minY, minX+nationalgrid.SquareSize, minY+nationalgrid.SquareSize))
		} else if c := clip(g, minX, minY, nationalgrid.SquareSize); c != nil && !c.IsEmpty() {
			piece = c
		}

		if piece == nil {
			continue
		}

		k := square + name

		grp, ok := groups[k]
		if !ok {
			grp = &dissolveGroup{square: square, values: values}
			groups[k] = grp
		}

		grp.pieces = append(grp.pieces, piece)
	}
}

// addDissolvedRows stores each group's pieces joined into one area, or into
// lines merged end to end, simplified to the layer's tolerance: a row per
// square and group, whose id is the square's letters and the group's number
// there.
func addDissolvedRows(key string, l products.Layer, groups map[string]*dissolveGroup) map[string]int {
	made := map[string]int{}
	batch := loadBatchInserts(key)

	names := make([]string, 0, len(groups))
	for k := range groups {
		names = append(names, k)
	}

	sort.Strings(names) // so ids are the same on every import

	for _, k := range names {
		grp := groups[k]
		joined := collect(geos.TypeIDGeometryCollection, grp.pieces).UnaryUnion()

		if l.Storage == products.Lines {
			joined = joined.LineMerge()
		}

		if l.Simplify > 0 {
			joined = joined.TopologyPreserveSimplify(l.Simplify)
		}

		if l.Storage == products.Areas {
			joined = polygonal(joined)
		} else if parts := lineParts(joined); len(parts) > 0 {
			joined = collect(geos.TypeIDMultiLineString, parts)
		} else {
			joined = nil
		}

		if joined == nil {
			continue
		}

		r := clone(grp.values)
		r["ID"] = fmt.Sprintf("%s.%d", strings.ToUpper(grp.square), made[grp.square])
		r["GRIDREF"] = products.WholeSquare
		r["ogc_geom"] = joined.ToWKB()

		bk := l.Name + "." + grp.square
		batch[bk] = append(batch[bk], r)
		made[grp.square]++
	}

	saveBatchInserts(key, batch)

	return made
}

// addWholeRows stores a feature's whole geometry in each 10 km sub-square
// its bounding box touches, as District's features are stored.
func addWholeRows(key, layer string, row insert, g *geos.Geom, wkb []byte) map[string]int {
	made := map[string]int{}
	batch := loadBatchInserts(key)

	for square, subs := range nationalgrid.GetSubSquares(g.Bounds()) {
		k := layer + "." + square

		for _, sub := range subs {
			r := clone(row)
			r["GRIDREF"] = sub
			r["ogc_geom"] = wkb

			batch[k] = append(batch[k], r)
			made[square]++
		}
	}

	saveBatchInserts(key, batch)

	return made
}

// addAreaRows stores an area clipped to each 10 km sub-square it covers (to
// each 100 km square if coarse), as the filled piece within it: a row per
// piece, whose id is the feature's id and the square (and sub-square).
// Pieces are clipped to the squares exactly, so together they make the
// whole area; squares the area's bounding box touches but the area does not
// reach get no row.
func addAreaRows(key, layer string, row insert, g *geos.Geom, coarse bool) map[string]int {
	made := map[string]int{}
	batch := loadBatchInserts(key)

	if !g.IsValid() {
		g = g.MakeValid()
	}

	for square, subs := range nationalgrid.GetSubSquares(g.Bounds()) {
		minX, minY, ok := squareOrigin(square)
		if !ok {
			continue
		}

		inSquare := polygonal(g.ClipByRect(minX, minY, minX+nationalgrid.SquareSize, minY+nationalgrid.SquareSize))
		if inSquare == nil {
			continue
		}

		k := layer + "." + square

		if coarse {
			r := clone(row)
			r["ID"] = fmt.Sprintf("%v.%s", row["ID"], strings.ToUpper(square))
			r["GRIDREF"] = products.WholeSquare
			r["ogc_geom"] = inSquare.ToWKB()

			batch[k] = append(batch[k], r)
			made[square]++

			continue
		}

		for _, sub := range subs {
			sx := minX + float64(sub/10)*nationalgrid.SubSquareSize
			sy := minY + float64(sub%10)*nationalgrid.SubSquareSize

			piece := polygonal(inSquare.ClipByRect(sx, sy, sx+nationalgrid.SubSquareSize, sy+nationalgrid.SubSquareSize))
			if piece == nil {
				continue
			}

			r := clone(row)
			r["ID"] = fmt.Sprintf("%v.%s%02d", row["ID"], strings.ToUpper(square), sub)
			r["GRIDREF"] = sub
			r["ogc_geom"] = piece.ToWKB()

			batch[k] = append(batch[k], r)
			made[square]++
		}
	}

	saveBatchInserts(key, batch)

	return made
}

// polygonal is the polygons of g, with any area, as one geometry, or nil if
// it has none: clipping an area to a rectangle can leave lines and points
// along the rectangle's edge, which are not part of the area.
func polygonal(g *geos.Geom) *geos.Geom {
	if g == nil || g.IsEmpty() {
		return nil
	}

	var polys []*geos.Geom

	var gather func(*geos.Geom)
	gather = func(g *geos.Geom) {
		switch g.TypeID() {
		case geos.TypeIDPolygon:
			if g.Area() > 0 {
				polys = append(polys, g.Clone())
			}
		case geos.TypeIDMultiPolygon, geos.TypeIDGeometryCollection:
			for i := range g.NumGeometries() {
				gather(g.Geometry(i))
			}
		case geos.TypeIDPoint, geos.TypeIDLineString, geos.TypeIDLinearRing, geos.TypeIDMultiPoint, geos.TypeIDMultiLineString:
			// left along a clipping edge: not part of the area
		}
	}

	gather(g)

	switch len(polys) {
	case 0:
		return nil
	case 1:
		return polys[0]
	}

	return collect(geos.TypeIDMultiPolygon, polys)
}

// collect makes a collection of geometries that may come from different
// GEOS contexts, which a collection cannot mix: each is copied into a new
// context first.
func collect(typeID geos.TypeID, geoms []*geos.Geom) *geos.Geom {
	ctx := geos.NewContext()
	own := make([]*geos.Geom, 0, len(geoms))

	for _, g := range geoms {
		c, err := ctx.NewGeomFromWKB(g.ToWKB())
		if err != nil {
			continue // a geometry GEOS made is always readable
		}

		own = append(own, c)
	}

	return ctx.NewCollection(typeID, own)
}

// layerRow is a record's columns: its id, and each of the layer's fields
// from the source field mapped to it, or NULL.
func layerRow(l products.Layer, attrs insert, n int) insert {
	row := insert{}

	id := strconv.Itoa(n + 1)
	if v := idText(attrs[l.IDField]); l.IDField != "" && v != "" {
		id = v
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

// idText is an id field's value as text: shapefiles hold ids as text, and
// GeoPackages often as numbers. Empty for no value.
func idText(v any) string {
	switch v := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	default:
		return fmt.Sprint(v)
	}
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
// each 10 km sub-square it crosses (each 100 km square if coarse): a row per
// line piece, whose id is the feature's id, the square and sub-square, and
// the piece's number there.
func addLineRows(key, layer string, row insert, g *geos.Geom, coarse bool) map[string]int {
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

		if coarse {
			for i, line := range lineParts(inSquare) {
				r := clone(row)
				r["ID"] = fmt.Sprintf("%v.%s.%d", row["ID"], strings.ToUpper(square), i)
				r["GRIDREF"] = products.WholeSquare
				r["ogc_geom"] = line.ToWKB()

				k := layer + "." + square
				batch[k] = append(batch[k], r)
				made[square]++
			}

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
