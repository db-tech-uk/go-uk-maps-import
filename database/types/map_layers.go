package types

import (
	"sort"

	"github.com/db-tech-uk/go-nationalgrid"
)

type LayerType []string

type LayerTypes map[string]LayerType

func (l LayerTypes) Ordered() []string {
	keys := make([]string, 0, len(l))

	for k := range l {
		keys = append(keys, k)
	}

	sort.Strings(keys)

	return keys
}

//nolint:goconst
var MapLayers = LayerTypes{
	"administrative_boundary":       {"ID", "GRIDREF", "CLASSIFICA", "FEATCODE"},
	"building":                      {"ID", "GRIDREF", "FEATCODE"},
	"electricity_transmission_line": {"ID", "GRIDREF", "FEATCODE"},
	"foreshore":                     {"ID", "GRIDREF", "FEATCODE"},
	"functional_site":               {"ID", "GRIDREF", "DISTNAME", "CLASSIFICA", "FEATCODE"},
	"glasshouse":                    {"ID", "GRIDREF", "FEATCODE"},
	"motorway_junction":             {"ID", "GRIDREF", "JUNCTNUM", "FEATCODE"},
	"named_place":                   {"ID", "GRIDREF", "DISTNAME", "HTMLNAME", "CLASSIFICA", "FONTHEIGHT", "ORIENTATIO", "FEATCODE"},
	"ornament":                      {"ID", "GRIDREF", "FEATCODE"},
	"railway_station":               {"ID", "GRIDREF", "DISTNAME", "CLASSIFICA", "FEATCODE"},
	"railway_track":                 {"ID", "GRIDREF", "CLASSIFICA", "FEATCODE"},
	"railway_tunnel":                {"ID", "GRIDREF", "FEATCODE"},
	"road_tunnel":                   {"ID", "GRIDREF", "FEATCODE"},
	"road":                          {"ID", "GRIDREF", "DISTNAME", "ROADNUMBER", "CLASSIFICA", "DRAWLEVEL", "OVERRIDE", "FEATCODE"},
	"roundabout":                    {"ID", "GRIDREF", "CLASSIFICA", "FEATCODE"},
	"spot_height":                   {"ID", "GRIDREF", "HEIGHT", "FEATCODE"},
	"surface_water_area":            {"ID", "GRIDREF", "FEATCODE"},
	"surface_water_line":            {"ID", "GRIDREF", "FEATCODE"},
	"tidal_boundary":                {"ID", "GRIDREF", "CLASSIFICA", "FEATCODE"},
	"tidal_water":                   {"ID", "GRIDREF", "FEATCODE"},
	"woodland":                      {"ID", "GRIDREF", "FEATCODE"},
}

// Active is the layers the database engines create, clear down and count: the
// layers of the products being worked on. It is District's layers unless
// SetActive is called.
var Active = MapLayers

// SetActive sets the layers the database engines work on.
func SetActive(layers LayerTypes) {
	Active = layers
}

// SingleSquare names the one table of a layer stored whole in a single
// table, rather than a table per 100 km square: a search index, read without
// regard to place (see SetSingle).
const SingleSquare = "GB"

// single is the layers stored in a single table.
var single = map[string]bool{}

// SetSingle sets the layers stored in a single table, SingleSquare.
func SetSingle(layers []string) {
	single = map[string]bool{}
	for _, l := range layers {
		single[l] = true
	}
}

// Squares is the squares a layer has a table for, in order: SingleSquare for
// a single table layer, otherwise every 100 km square.
func Squares(layer string) []string {
	if single[layer] {
		return []string{SingleSquare}
	}

	squares := make([]string, 0, len(nationalgrid.NationalGridSquares))
	for sq := range nationalgrid.NationalGridSquares {
		squares = append(squares, sq)
	}

	sort.Strings(squares)

	return squares
}

// TableCount is the number of tables of the active layers.
func TableCount() int {
	n := 0
	for l := range Active {
		n += len(Squares(l))
	}

	return n
}
