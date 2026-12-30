package products

import (
	"slices"
	"strings"
	"unicode"
)

// openNamesKept are the local types of OS Open Names kept for place search,
// by rank class: settlements by size, then stations, then roads. A road's
// sections (one per place a long road passes through, and how numbered
// roads are mostly given) rank with the road. Postcodes and natural
// features are left out.
var openNamesKept = map[string]int{
	"City":                     1,
	"Town":                     2,
	"Village":                  3,
	"Hamlet":                   4,
	"Other Settlement":         4,
	"Suburban Area":            5,
	"Railway Station":          6,
	"Named Road":               7,
	"Section Of Named Road":    7,
	"Numbered Road":            8,
	"Section Of Numbered Road": 8,
}

// NameRank is a local type's rank class, 1 the most important; 0 for a type
// not kept.
func NameRank(localType string) int {
	return openNamesKept[localType]
}

// openNamesWhere chooses the kept local types' rows.
func openNamesWhere() string {
	types := make([]string, 0, len(openNamesKept))
	for t := range openNamesKept {
		types = append(types, t)
	}

	slices.Sort(types)

	return "local_type IN ('" + strings.Join(types, "', '") + "')"
}

// folded are letters with accents, as Welsh and Gaelic names have them, and
// their plain letters.
var folded = map[rune]rune{
	'à': 'a', 'á': 'a', 'â': 'a', 'ä': 'a', 'ã': 'a', 'å': 'a',
	'è': 'e', 'é': 'e', 'ê': 'e', 'ë': 'e',
	'ì': 'i', 'í': 'i', 'î': 'i', 'ï': 'i',
	'ò': 'o', 'ó': 'o', 'ô': 'o', 'ö': 'o', 'õ': 'o',
	'ù': 'u', 'ú': 'u', 'û': 'u', 'ü': 'u',
	'ŵ': 'w', 'ẁ': 'w', 'ẃ': 'w', 'ẅ': 'w',
	'ŷ': 'y', 'ỳ': 'y', 'ý': 'y', 'ÿ': 'y',
	'ç': 'c', 'ñ': 'n',
}

// maxWord is the longest word stored, in letters: longer words are cut.
const maxWord = 64

// NormalWords is a name's words as place search matches them: lower case,
// accents folded, apostrophes dropped ("St Mary's" is "st", "marys"), and
// split at anything else that is not a letter or digit ("Ashton-under-Lyne"
// is "ashton", "under", "lyne"). The tile server normalises queries the same
// way.
func NormalWords(s string) []string {
	var b strings.Builder

	for _, r := range strings.ToLower(s) {
		if f, ok := folded[r]; ok {
			r = f
		}

		switch {
		case r == '\'' || r == '’' || r == '‘':
			continue
		case r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			b.WriteRune(r)
		default:
			b.WriteRune(' ')
		}
	}

	words := strings.Fields(b.String())
	for i, w := range words {
		if len(w) > maxWord {
			words[i] = w[:maxWord]
		}
	}

	return words
}

// NameWord is a word a name is found by.
type NameWord struct {
	Word string

	// InName says the word is the name's own, not its place's, district's
	// or county's.
	InName bool
}

// NameWords is the distinct words a name is found by: its own and its second
// name's, then its place's, district's and county's. A word in both the name
// and its place is the name's.
func NameWords(name, name2, place, district, county string) []NameWord {
	var out []NameWord

	seen := map[string]int{}

	add := func(s string, inName bool) {
		for _, w := range NormalWords(s) {
			if i, ok := seen[w]; ok {
				out[i].InName = out[i].InName || inName
				continue
			}

			seen[w] = len(out)
			out = append(out, NameWord{w, inName})
		}
	}

	add(name, true)
	add(name2, true)
	add(place, false)
	add(district, false)
	add(county, false)

	return out
}

// Open Names' columns as stored, and its GeoPackage table.
const (
	openNamesTable = "named_place"

	nameKey    = "NAME_KEY"
	localType  = "LOCAL_TYPE"
	nameRank   = "NAME_RANK"
	place      = "PLACE"
	district   = "DISTRICT"
	county     = "COUNTY"
	fieldName2 = "NAME2"
)

// openNamesLayers are OS Open Names (GeoPackage, GB, table named_place:
// points, with id, name1, name2, type, local_type, mbr_xmin to mbr_ymax,
// populated_place, district_borough, county_unitary and more), as a search
// index of places, roads and stations, each a single table:
//
//   - opennames_name: a row per kept feature, with its names, its name's
//     normal form (NAME_KEY), local type, rank class, place, district,
//     county and box (BOX_XMIN to BOX_YMAX), its point as the geometry;
//   - opennames_word: a row per distinct word of each kept feature's names,
//     place, district and county (see NameWords), with the feature's id,
//     whether the word is its name's, and its rank class: indexed by
//     (IN_NAME, NAME_RANK, WORD) and (NAME_ID, WORD), for prefix lookups a
//     rank group at a time (see types.Indexes).
func openNamesLayers() []Layer {
	nameFields := []string{fieldName1, fieldName2, nameKey, localType, nameRank, place, district, county, "BOX_XMIN", "BOX_YMIN", "BOX_XMAX", "BOX_YMAX"}

	return []Layer{
		{
			Name: OpenNames + "_name", Source: gpkgFiles, Table: openNamesTable, Where: openNamesWhere(), IDField: "id",
			Fields: nameFields,
			Map: map[string]string{
				fieldName1: "name1", fieldName2: "name2", localType: "local_type",
				place: "populated_place", district: "district_borough", county: "county_unitary",
				"BOX_XMIN": "mbr_xmin", "BOX_YMIN": "mbr_ymin", "BOX_XMAX": "mbr_xmax", "BOX_YMAX": "mbr_ymax",
			},
			Storage: Single,
		},
		{
			Name: OpenNames + "_word", Source: gpkgFiles, Table: openNamesTable, Where: openNamesWhere(), IDField: "id",
			Fields:  []string{"WORD", "NAME_ID", "IN_NAME", nameRank},
			Map:     map[string]string{},
			Storage: Words,
		},
	}
}

// NameRow completes an Open Names name row read from the GeoPackage: its
// name's normal form and its rank class.
func NameRow(row map[string]any) {
	row[nameKey] = strings.Join(NormalWords(text(row[fieldName1])), " ")
	row[nameRank] = NameRank(text(row[localType]))
}

// WordRows is the word rows of an Open Names feature, from its GeoPackage
// attributes: one per word it is found by, each with the feature's id.
func WordRows(id string, attrs map[string]any) []map[string]any {
	words := NameWords(text(attrs["name1"]), text(attrs["name2"]), text(attrs["populated_place"]),
		text(attrs["district_borough"]), text(attrs["county_unitary"]))
	rank := NameRank(text(attrs["local_type"]))

	rows := make([]map[string]any, 0, len(words))

	for _, w := range words {
		in := 0
		if w.InName {
			in = 1
		}

		rows = append(rows, map[string]any{"WORD": w.Word, "NAME_ID": id, "IN_NAME": in, nameRank: rank})
	}

	return rows
}

// text is a GeoPackage value as text; empty for none.
func text(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case []byte:
		return string(v)
	default:
		return ""
	}
}
