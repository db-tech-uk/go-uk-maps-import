package types

// Index is an index on columns, beside the geometry's spatial index.
type Index struct {
	Name   string
	Fields []string
}

// Indexes are the indexes made on every table that has all their fields: a
// search index's words, read a rank group at a time by prefix
// (IN_NAME, NAME_RANK, WORD), and a name's words checked by prefix
// (NAME_ID, WORD).
var Indexes = []Index{
	{Name: "rank_word", Fields: []string{"IN_NAME", "NAME_RANK", wordField}},
	{Name: "name_word", Fields: []string{"NAME_ID", wordField}},
}

// wordField is a search index's word column.
const wordField = "WORD"

// TableIndexes is the indexes a table with fields has.
func TableIndexes(fields []string) []Index {
	has := map[string]bool{}
	for _, f := range fields {
		has[f] = true
	}

	var out []Index

	for _, ix := range Indexes {
		all := true
		for _, f := range ix.Fields {
			all = all && has[f]
		}

		if all {
			out = append(out, ix)
		}
	}

	return out
}

//nolint:goconst
var FieldTypes = map[string]string{
	// 64: room for a clipped piece's id, <id>.<square><sub-square>.<n>, of a
	// feature whose own id is a 36 character UUID (OS Open Greenspace);
	// tables made before keep their width
	"ID":         "varchar(64) NOT NULL",
	"GRIDREF":    "smallint NOT NULL",
	"FEATCODE":   "double precision DEFAULT NULL",
	"CLASSIFICA": "varchar(255) DEFAULT NULL",
	"DISTNAME":   "varchar(255) DEFAULT NULL",
	"JUNCTNUM":   "varchar(10) DEFAULT NULL",
	"HTMLNAME":   "varchar(255) DEFAULT NULL",
	"FONTHEIGHT": "varchar(22) DEFAULT NULL",
	"ORIENTATIO": "varchar(10) DEFAULT NULL",
	"ROADNUMBER": "varchar(10) DEFAULT NULL",
	"DRAWLEVEL":  "varchar(10) DEFAULT NULL",
	"OVERRIDE":   "varchar(10) DEFAULT NULL",
	"HEIGHT":     "varchar(10) DEFAULT NULL",

	// Boundary-Line
	"NAME":       "varchar(100) DEFAULT NULL",
	"DESCRIPTIO": "varchar(50) DEFAULT NULL",
	"AREA_CODE":  "varchar(3) DEFAULT NULL",
	"CODE":       "varchar(10) DEFAULT NULL",

	// Open Rivers
	"NAME1":      "varchar(250) DEFAULT NULL",
	"FORM":       "varchar(50) DEFAULT NULL",
	"FICTITIOUS": "varchar(5) DEFAULT NULL",

	// OpenMap Local
	"SITETHEME":  "varchar(50) DEFAULT NULL",
	"BUILDGTHEM": "varchar(50) DEFAULT NULL",
	"TYPE":       "varchar(100) DEFAULT NULL",
	"RATEDVOLT":  "varchar(10) DEFAULT NULL",
	"CHARGEMETH": "varchar(30) DEFAULT NULL",

	// Zoomstack (TYPE, NAME, NAME1 and HEIGHT are shared)
	"NUMBER": "varchar(20) DEFAULT NULL",
	"LEVEL":  "smallint DEFAULT NULL",

	// Open Greenspace (NAME1 is shared)
	"SITE_FUNCTION": "varchar(50) DEFAULT NULL",
	"ACCESS_TYPE":   "varchar(30) DEFAULT NULL",
	"SITE":          "varchar(36) DEFAULT NULL",

	// Open Built Up Areas (NAME1 is shared)
	"AREA_HA": "double precision DEFAULT NULL",

	// Open Names (NAME1 is shared)
	"NAME2":      "varchar(250) DEFAULT NULL",
	"NAME_KEY":   "varchar(255) DEFAULT NULL",
	"LOCAL_TYPE": "varchar(40) DEFAULT NULL",
	"NAME_RANK":  "smallint DEFAULT NULL",
	"PLACE":      "varchar(100) DEFAULT NULL",
	"DISTRICT":   "varchar(100) DEFAULT NULL",
	"COUNTY":     "varchar(100) DEFAULT NULL",
	"BOX_XMIN":   "double precision DEFAULT NULL",
	"BOX_YMIN":   "double precision DEFAULT NULL",
	"BOX_XMAX":   "double precision DEFAULT NULL",
	"BOX_YMAX":   "double precision DEFAULT NULL",
	wordField:    "varchar(64) NOT NULL",
	"NAME_ID":    "varchar(64) NOT NULL",
	"IN_NAME":    "smallint NOT NULL",
}
