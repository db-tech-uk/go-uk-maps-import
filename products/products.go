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
)

// Download formats and source fields named more than once.
const (
	formatShapefile = "ESRI® Shapefile"
	fieldAreaCode   = "AREA_CODE"
	fieldPolygonID  = "POLYGON_ID"
	fieldCode       = "CODE"
	fieldName       = "NAME"
	fieldDesc       = "DESCRIPTIO"
	fieldID         = "ID"
	fieldFeatCode   = "FEATCODE"
	fieldClass      = "CLASSIFICA"
	fieldDistName   = "DISTNAME"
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
			Fields:  []string{"NAME1", "FORM", "FICTITIOUS"},
			Map:     map[string]string{"NAME1": "name1", "FORM": "form", "FICTITIOUS": "fictitious"},
			IDField: "identifier",
			Storage: Whole,
		}},
	},
	OpenMapLocal: {
		ID: OpenMapLocal, Name: "OS OpenMap Local",
		Download: Download{Product: "OpenMapLocal", Format: formatShapefile},
		Layers:   openMapLocalLayers(),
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
		{"car_charging_point", "CarChargingPoint", []string{"TYPE", "RATEDVOLT", "CHARGEMETH"}},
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

// Has says whether ps includes the product with id.
func Has(ps []Product, id string) bool {
	return slices.ContainsFunc(ps, func(p Product) bool { return p.ID == id })
}
