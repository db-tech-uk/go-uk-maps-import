// Package products defines the OS OpenData products the importer handles: how
// each is downloaded, which layers it has and how they are stored.
package products

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"go-uk-maps-import/database/types"
)

// Storage is how a vector layer's features are stored. Every layer has a
// database (or schema) of its own, with a table per 100 km grid square.
type Storage int

const (
	// Whole stores each feature's whole geometry in every 10 km sub-square
	// its bounding box touches: how District is stored.
	Whole Storage = iota
	// Lines stores the outlines of each feature, clipped to each 10 km
	// sub-square they cross, one row per feature and sub-square. Lines do
	// not draw false edges where they are clipped, as polygons would, and
	// large areas are not copied whole into every sub-square.
	Lines
	// Polygons stores each feature's whole geometry once in every 100 km
	// square its bounding box touches, for uses that need areas.
	Polygons
	// Areas stores each area clipped to each 10 km sub-square it covers, as
	// the filled piece within it: drawn filled, the pieces make the whole
	// area, and large areas, such as land, are not copied into every
	// sub-square their bounding box touches.
	Areas
	// Single stores each feature once, whole, in the layer's one table
	// (types.SingleSquare), not in a table per square: for a search index,
	// read without regard to place.
	Single
	// Words stores, in the layer's one table, a row per word a feature is
	// found by (see WordRows): a search index's words.
	Words
)

// WholeSquare is the GRIDREF of a row that covers its whole 100 km square,
// as Polygons rows do.
const WholeSquare = -1

// Layer is a vector product's layer and how it is read and stored.
type Layer struct {
	// Name is the database (or schema) the layer is stored in.
	Name string

	// Source is the shapefile, as a path inside the product's download, or,
	// for a product downloaded per 100 km square, a pattern of file names
	// (see IsPattern), such as "??_Building.shp", matched in every folder of
	// the download: each square's file is imported into the one layer.
	Source string

	// Fields are the layer's columns after ID and GRIDREF, each filled from
	// the source field Map names; columns with no source are NULL.
	Fields []string
	Map    map[string]string

	// IDField is the source field holding a feature's id; with none, the
	// record number is used.
	IDField string

	Storage Storage

	// Table is, for a product published as a GeoPackage, the table the layer
	// is read from; Source is then the GeoPackage file. Where, if set, is an
	// SQL condition choosing the table's rows for the layer, as a table
	// split into layers by class.
	Table, Where string

	// Coarse clips Lines and Areas to whole 100 km squares (GRIDREF
	// WholeSquare) rather than 10 km sub-squares: for layers drawn when
	// zoomed out, whose tiles would otherwise read thousands of pieces.
	Coarse bool

	// Simplify, if more than 0, simplifies each feature to this tolerance
	// in metres, keeping its topology: for copies drawn only when zoomed
	// out, where finer detail is under a pixel.
	Simplify float64

	// Dissolve, for coarse Areas and Lines, joins the pieces in a square of
	// the features with the same values in the layer's columns, into one
	// area or into lines merged end to end, before they are simplified and
	// stored: a row per square and set of values, for layers of many small
	// features drawn zoomed out, such as land and national roads.
	Dissolve bool
}

// IsPattern says whether the layer's Source is a pattern of file names
// rather than a path.
func (l Layer) IsPattern() bool {
	return strings.ContainsAny(l.Source, "*?[")
}

// Columns is every column of the layer's tables, as the database creates them.
func (l Layer) Columns() []string {
	return append([]string{"ID", "GRIDREF"}, l.Fields...)
}

// Download picks a product's files from the OS downloads API.
type Download struct {
	// Product is the OS downloads API's product id.
	Product string

	// Format and Subformat select the download, as the API names them.
	Format, Subformat string

	// Area is "GB" for a single download of Great Britain, or "" for every
	// download but GB's, one per 100 km square.
	Area string
}

// Product is an OS OpenData product, imported into the database.
type Product struct {
	ID       string
	Name     string
	Download Download

	// Layers are the product's layers. District's are its existing layers
	// (types.MapLayers), imported as before.
	Layers []Layer
}

// The products, by id.
const (
	District     = "district"
	BoundaryLine = "boundaryline"
	OpenRivers   = "openrivers"
	OpenMapLocal = "openmaplocal"
	Zoomstack    = "zoomstack"

	OpenGreenspace = "opengreenspace"
	BuiltUpAreas   = "builtupareas"
	OpenNames      = "opennames"
)

// Download formats and source fields named more than once.
const (
	formatShapefile  = "ESRI® Shapefile"
	formatGeoPackage = "GeoPackage"
	gpkgFiles        = "*.gpkg" // a GeoPackage product's file, wherever its download puts it
	fieldAreaCode    = "AREA_CODE"
	fieldPolygonID   = "POLYGON_ID"
	fieldCode        = "CODE"
	fieldName        = "NAME"
	fieldDesc        = "DESCRIPTIO"
	fieldID          = "ID"
	fieldFeatCode    = "FEATCODE"
	fieldClass       = "CLASSIFICA"
	fieldDistName    = "DISTNAME"
	fieldType        = "TYPE"
	fieldName1       = "NAME1"
)

// Default is the products worked on when none are named.
var Default = []string{District}

var all = map[string]Product{
	District: {
		ID: District, Name: "OS VectorMap District",
		Download: Download{Product: "VectorMapDistrict", Format: formatShapefile},
		Layers:   districtLayers(),
	},
	BoundaryLine: {
		ID: BoundaryLine, Name: "OS Boundary-Line",
		Download: Download{Product: "BoundaryLine", Format: formatShapefile, Area: "GB"},
		Layers:   boundaryLineLayers(),
	},
	OpenRivers: {
		ID: OpenRivers, Name: "OS Open Rivers",
		Download: Download{Product: "OpenRivers", Format: formatShapefile, Area: "GB"},
		Layers: []Layer{{
			Name:    OpenRivers + "_watercourse_link",
			Source:  "data/WatercourseLink.shp",
			Fields:  []string{fieldName1, "FORM", "FICTITIOUS"},
			Map:     map[string]string{fieldName1: "name1", "FORM": "form", "FICTITIOUS": "fictitious"},
			IDField: "identifier",
			Storage: Whole,
		}},
	},
	OpenMapLocal: {
		ID: OpenMapLocal, Name: "OS OpenMap Local",
		Download: Download{Product: "OpenMapLocal", Format: formatShapefile},
		Layers:   openMapLocalLayers(),
	},
	Zoomstack: {
		ID: Zoomstack, Name: "OS Open Zoomstack",
		Download: Download{Product: "OpenZoomstack", Format: formatGeoPackage, Area: "GB"},
		Layers:   zoomstackLayers(),
	},
	OpenGreenspace: {
		ID: OpenGreenspace, Name: "OS Open Greenspace",
		Download: Download{Product: "OpenGreenspace", Format: formatGeoPackage, Area: "GB"},
		Layers:   openGreenspaceLayers(),
	},
	BuiltUpAreas: {
		ID: BuiltUpAreas, Name: "OS Open Built Up Areas",
		Download: Download{Product: "BuiltUpAreas", Format: formatGeoPackage, Area: "GB"},
		Layers:   builtUpAreasLayers(),
	},
	OpenNames: {
		ID: OpenNames, Name: "OS Open Names",
		Download: Download{Product: "OpenNames", Format: formatGeoPackage, Area: "GB"},
		Layers:   openNamesLayers(),
	},
}

// districtLayers are District's layers as the importer has always stored them.
func districtLayers() []Layer {
	layers := make([]Layer, 0, len(types.MapLayers))
	for _, name := range types.MapLayers.Ordered() {
		layers = append(layers, Layer{Name: name, Fields: types.MapLayers[name][2:], Storage: Whole})
	}

	return layers
}

// boundaryLineLayers are Boundary-Line's 18 layers: each area layer as
// clipped outlines, for drawing, and as whole polygons, for areas; high water
// as lines alone.
func boundaryLineLayers() []Layer {
	// standard Boundary-Line fields
	std := map[string]string{fieldName: fieldName, fieldDesc: fieldDesc, fieldAreaCode: fieldAreaCode, fieldCode: fieldCode}
	named := map[string]string{fieldName: fieldName, fieldDesc: fieldDesc}

	areas := []struct {
		name, source string
		fields       map[string]string
		id           string
	}{
		{"country", "Data/Supplementary_Country/country_region.shp", std, fieldPolygonID},
		{"english_region", "Data/GB/english_region_region.shp", std, fieldPolygonID},
		{"county", "Data/GB/county_region.shp", std, fieldPolygonID},
		{"county_electoral_division", "Data/GB/county_electoral_division_region.shp", std, fieldPolygonID},
		{"district_borough_unitary", "Data/GB/district_borough_unitary_region.shp", std, fieldPolygonID},
		{"district_borough_unitary_ward", "Data/GB/district_borough_unitary_ward_region.shp", std, fieldPolygonID},
		{"unitary_electoral_division", "Data/GB/unitary_electoral_division_region.shp", std, fieldPolygonID},
		{"parish", "Data/GB/parish_region.shp", std, fieldPolygonID},
		{"community_ward", "Data/Wales/community_ward_region.shp", named, ""},
		{"westminster_const", "Data/GB/westminster_const_region.shp", std, fieldPolygonID},
		{"greater_london_const", "Data/GB/greater_london_const_region.shp", std, fieldPolygonID},
		{"scotland_and_wales_const", "Data/GB/scotland_and_wales_const_region.shp", std, fieldPolygonID},
		{"scotland_and_wales_region", "Data/GB/scotland_and_wales_region.shp", std, fieldPolygonID},
		{"ceremonial_counties", "Data/Supplementary_Ceremonial/Boundary-line-ceremonial-counties_region.shp", named, ""},
		{"historic_counties", "Data/Supplementary_Historical/Boundary-line-historic-counties_region.shp", named, ""},
		{"historic_european_region", "Data/Supplementary_Historic_European_Region/historic_european_region_region.shp", named, ""},
		{"polling_districts_england", "Data/Polling Districts England/Shape/polling_districts_England_region.shp",
			map[string]string{fieldName: "Ward", fieldCode: "PD_ID"}, "OBJECTID"},
	}

	fields := []string{fieldName, fieldDesc, fieldAreaCode, fieldCode}
	layers := make([]Layer, 0, 2*len(areas)+1)

	for _, a := range areas {
		base := Layer{Source: a.source, Fields: fields, Map: a.fields, IDField: a.id}

		lines, polygons := base, base
		lines.Name, lines.Storage = BoundaryLine+"_"+a.name, Lines
		polygons.Name, polygons.Storage = BoundaryLine+"_"+a.name+"_polygon", Polygons

		layers = append(layers, lines, polygons)
	}

	return append(layers, Layer{
		Name:    BoundaryLine + "_high_water",
		Source:  "Data/GB/high_water_polyline.shp",
		Fields:  fields,
		Map:     map[string]string{fieldDesc: fieldDesc, fieldCode: fieldCode},
		IDField: "LINK_ID",
		Storage: Lines,
	})
}

// openMapLocalLayers are OpenMap Local's 20 layers. It is downloaded per 100
// km square, as District is, with District's file names, fields and storage:
// each layer's file in every square is imported into the one layer. A
// feature crossing a square's edge is in both squares' files, whole and with
// the same id, so its rows are the same row twice and the second replaces
// the first.
func openMapLocalLayers() []Layer {
	layers := []struct {
		name, file string
		fields     []string
	}{
		{"building", "Building", nil},
		{"car_charging_point", "CarChargingPoint", []string{fieldType, "RATEDVOLT", "CHARGEMETH"}},
		{"electricity_transmission_line", "ElectricityTransmissionLine", nil},
		{"foreshore", "Foreshore", nil},
		{"functional_site", "FunctionalSite", []string{fieldDistName, "SITETHEME", fieldClass}},
		{"glasshouse", "Glasshouse", nil},
		{"important_building", "ImportantBuilding", []string{fieldDistName, "BUILDGTHEM", fieldClass}},
		{"motorway_junction", "MotorwayJunction", []string{"JUNCTNUM"}},
		{"named_place", "NamedPlace", []string{fieldDistName, "HTMLNAME", fieldClass, "FONTHEIGHT", "ORIENTATIO"}},
		{"railway_station", "RailwayStation", []string{fieldDistName, fieldClass}},
		{"railway_track", "RailwayTrack", []string{fieldClass}},
		{"railway_tunnel", "RailwayTunnel", nil},
		{"road", "Road", []string{fieldDistName, "ROADNUMBER", fieldClass, "DRAWLEVEL", "OVERRIDE"}},
		{"road_tunnel", "RoadTunnel", nil},
		{"roundabout", "Roundabout", []string{fieldClass}},
		{"surface_water_area", "SurfaceWater_Area", nil},
		{"surface_water_line", "SurfaceWater_Line", nil},
		{"tidal_boundary", "TidalBoundary", []string{fieldClass}},
		{"tidal_water", "TidalWater", nil},
		{"woodland", "Woodland", nil},
	}

	out := make([]Layer, 0, len(layers))

	for _, l := range layers {
		fields := append(append([]string{}, l.fields...), fieldFeatCode)

		same := make(map[string]string, len(fields))
		for _, f := range fields {
			same[f] = f
		}

		out = append(out, Layer{
			Name:    OpenMapLocal + "_" + l.name,
			Source:  "??_" + l.file + ".shp",
			Fields:  fields,
			Map:     same,
			IDField: fieldID,
			Storage: Whole,
		})
	}

	return out
}

// zoomstackLayers are Zoomstack's layers, read from the tables of its
// GeoPackage. OS's Road style draws each table's classes at their own zooms,
// so a table is split into layers by the zooms they are drawn at: those
// drawn when zoomed out are kept in 100 km squares (Coarse) and simplified
// to under a pixel at their zooms; land, national roads and boundaries,
// drawn at every zoom, have simplified copies for zoomed out (_low), land's
// joined into one area and national roads' merged into lines per square
// (Dissolve), so a tile of the whole country reads few features.
func zoomstackLayers() []Layer {
	typ := func(classes ...string) string {
		return "type IN ('" + strings.Join(classes, "', '") + "')"
	}

	// a layer: the table it is read from, and a suffix naming the part of
	// the table it holds, if it holds part
	type spec struct {
		table, suffix, where string
		fields               []string
		storage              Storage
		coarse, dissolve     bool
		simplify             float64
	}

	roads := []string{fieldType, fieldName, "NUMBER", "LEVEL"}
	typed := []string{fieldType}
	names := []string{fieldType, fieldName1}
	major := typ("Country", "Capital", "City", "Town", "National Park")

	const (
		land, woodland, water, urban = "land", "woodland", "surfacewater", "urban_areas"
		nationalRoads, waterlines    = "roads_national", "waterlines"
		national, regional, local    = "_national", "_regional", "_local"
		low                          = "_low"
	)

	specs := []spec{
		{table: "airports", fields: []string{fieldName}, storage: Whole},
		{table: "boundaries", fields: typed, storage: Lines, coarse: true},
		{table: "boundaries", suffix: low, fields: typed, storage: Lines, coarse: true, simplify: 50},
		{table: "contours", fields: []string{fieldType, "HEIGHT"}, storage: Lines},
		{table: "district_buildings", storage: Whole},
		{table: "local_buildings", storage: Whole},
		{table: "etl", storage: Whole},
		{table: "foreshore", storage: Areas},
		{table: "greenspace", fields: typed, storage: Whole},
		{table: "sites", fields: typed, storage: Whole},
		{table: "rail", fields: typed, storage: Lines},
		{table: "railway_stations", fields: []string{fieldType, fieldName}, storage: Whole},
		{table: "national_parks", storage: Areas, coarse: true},

		{table: land, storage: Areas},
		{table: land, suffix: low, storage: Areas, coarse: true, dissolve: true, simplify: 100},

		{table: "names", suffix: "_major", where: major, fields: names, storage: Whole},
		{table: "names", where: "NOT " + major, fields: names, storage: Whole},

		{table: nationalRoads, suffix: low, fields: roads, storage: Lines, coarse: true, dissolve: true, simplify: 50},
		{table: nationalRoads, fields: roads, storage: Lines},
		{table: "roads_regional", fields: roads, storage: Lines},
		{table: "roads_local", fields: roads, storage: Lines},

		{table: water, suffix: national, where: typ("National"), storage: Areas, coarse: true, simplify: 50},
		{table: water, suffix: regional, where: typ("Regional"), storage: Areas},
		{table: water, suffix: local, where: typ("Local"), storage: Areas},

		{table: woodland, suffix: national, where: typ("National"), storage: Areas, coarse: true, simplify: 50},
		{table: woodland, suffix: regional, where: typ("Regional"), storage: Areas},
		{table: woodland, suffix: local, where: typ("Local"), storage: Areas},

		{table: urban, suffix: national, where: typ("National"), storage: Areas, coarse: true, simplify: 50},
		{table: urban, suffix: regional, where: typ("Regional"), storage: Areas},

		{table: waterlines, suffix: national, where: typ("National", "Regional"), fields: typed, storage: Lines, coarse: true, simplify: 25},
		{table: waterlines, suffix: "_district", where: typ("District"), fields: typed, storage: Lines},
		{table: waterlines, suffix: local, where: typ("Local", "MHW", "MLW"), fields: typed, storage: Lines},
	}

	layers := make([]Layer, 0, len(specs))

	for _, sp := range specs {
		m := make(map[string]string, len(sp.fields))
		for _, f := range sp.fields {
			m[f] = strings.ToLower(f)
		}

		layers = append(layers, Layer{
			Name:     Zoomstack + "_" + sp.table + sp.suffix,
			Source:   gpkgFiles,
			Table:    sp.table,
			Where:    sp.where,
			Fields:   sp.fields,
			Map:      m,
			IDField:  "id",
			Storage:  sp.storage,
			Coarse:   sp.coarse,
			Simplify: sp.simplify,
			Dissolve: sp.dissolve,
		})
	}

	return layers
}

// areaLayers are an area table of a GeoPackage stored twice, as Boundary-Line's
// areas are: its outlines clipped to the 10 km squares they cross (name), for
// edges, and its areas clipped to each 10 km square as filled pieces
// (name_polygon), for fills, so that no edge is drawn along a square's edge.
// fields are the columns kept, each read from its lower case namesake unless
// m names another.
func areaLayers(name, table, id string, fields []string, m map[string]string) []Layer {
	base := Layer{Source: gpkgFiles, Table: table, Fields: fields, Map: columnMap(fields, m), IDField: id}

	outlines, areas := base, base
	outlines.Name, outlines.Storage = name, Lines
	areas.Name, areas.Storage = name+"_polygon", Areas

	return []Layer{outlines, areas}
}

// columnMap reads each field from its lower case namesake, unless m names
// another source column.
func columnMap(fields []string, m map[string]string) map[string]string {
	out := make(map[string]string, len(fields))
	for _, f := range fields {
		out[f] = strings.ToLower(f)
		if src, ok := m[f]; ok {
			out[f] = src
		}
	}

	return out
}

// openGreenspaceLayers are OS Open Greenspace's two tables (GeoPackage, GB):
//
//   - greenspace_site: multipolygons, id, function (Play Space, Religious
//     Grounds, Public Park Or Garden, Playing Field, Other Sports Facility,
//     Allotments Or Community Growing Spaces, Cemetery, Tennis Court, Bowling
//     Green, Golf Course) and distinctive_name_1 to 4;
//   - access_point: points, id, access_type (Pedestrian, Motor Vehicle And
//     Pedestrian, Motor Vehicle) and ref_to_greenspace_site.
//
// Sites are stored as outlines and filled pieces (see areaLayers), with their
// function as SITE_FUNCTION, entrances whole.
func openGreenspaceLayers() []Layer {
	const (
		// SITE_FUNCTION, not FUNCTION: MySQL takes FUNCTION as a keyword in
		// INSERT and SELECT column lists
		function   = "SITE_FUNCTION"
		accessType = "ACCESS_TYPE"
		site       = "SITE"
	)

	layers := areaLayers(OpenGreenspace+"_site", "greenspace_site", "id",
		[]string{function, fieldName1}, map[string]string{function: "function", fieldName1: "distinctive_name_1"})

	return append(layers, Layer{
		Name:    OpenGreenspace + "_access_point",
		Source:  gpkgFiles,
		Table:   "access_point",
		Fields:  []string{accessType, site},
		Map:     columnMap([]string{accessType, site}, map[string]string{site: "ref_to_greenspace_site"}),
		IDField: "id",
		Storage: Whole,
	})
}

// builtUpAreasLayers are OS Open Built Up Areas' official built-up areas
// (GeoPackage, GB, table os_open_built_up_areas: multipolygons, gsscode,
// name1_text, name2_text, areahectares), stored as outlines and filled pieces
// (see areaLayers). Its two other tables, the built-up and non-built-up
// extents within each area, are not imported.
//
// A second copy, _low, kept in 100 km squares (Coarse) and simplified to
// lowBuiltUpSimplify metres, is drawn when zoomed out (web zooms 8 to 10),
// where a tile covering 150 km would otherwise read every 10 km piece of
// every area in full detail. Each area is simplified before it is clipped,
// so its pieces still meet exactly.
func builtUpAreasLayers() []Layer {
	const name, table, id = BuiltUpAreas + "_built_up_area", "os_open_built_up_areas", "gsscode"

	fields := []string{fieldName1, "AREA_HA"}
	m := map[string]string{fieldName1: "name1_text", "AREA_HA": "areahectares"}

	layers := areaLayers(name, table, id, fields, m)

	for _, l := range areaLayers(name+"_low", table, id, fields, m) {
		l.Coarse, l.Simplify = true, lowBuiltUpSimplify
		layers = append(layers, l)
	}

	return layers
}

// lowBuiltUpSimplify is the low built-up areas' tolerance, in metres: under
// half a pixel at web zoom 10 @2x (about 45 m a pixel), the deepest zoom they
// are drawn at.
const lowBuiltUpSimplify = 20

// IDs is every product id, sorted.
func IDs() []string {
	ids := make([]string, 0, len(all))
	for id := range all {
		ids = append(ids, id)
	}

	sort.Strings(ids)

	return ids
}

// ErrUnknown is wrapped by the error for a product the importer does not
// handle.
var ErrUnknown = fmt.Errorf("unknown product")

// Parse reads a comma-separated list of product ids, in the order given, each
// once. An empty list is Default.
func Parse(list string) ([]Product, error) {
	ids := Default
	if strings.TrimSpace(list) != "" {
		ids = strings.Split(list, ",")
	}

	var out []Product

	for _, id := range ids {
		id = strings.TrimSpace(strings.ToLower(id))

		p, ok := all[id]
		if !ok {
			return nil, fmt.Errorf("%w %q: the importer handles %s", ErrUnknown, id, strings.Join(IDs(), ", "))
		}

		if !slices.ContainsFunc(out, func(q Product) bool { return q.ID == id }) {
			out = append(out, p)
		}
	}

	return out, nil
}

// Get is the product with id.
func Get(id string) (Product, bool) {
	p, ok := all[id]

	return p, ok
}

// LayerTypes is the products' layers and their columns, as the
// database engines create, clear and count them.
func LayerTypes(ps []Product) types.LayerTypes {
	lt := types.LayerTypes{}

	for _, p := range ps {
		for _, l := range p.Layers {
			lt[l.Name] = l.Columns()
		}
	}

	return lt
}

// SingleLayers is the products' layers stored in a single table (Single and
// Words storage), as the database engines need to know (see
// types.SetSingle).
func SingleLayers(ps []Product) []string {
	var out []string

	for _, p := range ps {
		for _, l := range p.Layers {
			if l.Storage == Single || l.Storage == Words {
				out = append(out, l.Name)
			}
		}
	}

	return out
}

// Has says whether ps includes the product with id.
func Has(ps []Product, id string) bool {
	return slices.ContainsFunc(ps, func(p Product) bool { return p.ID == id })
}
