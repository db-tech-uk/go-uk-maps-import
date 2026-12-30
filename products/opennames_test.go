package products

import (
	"reflect"
	"strings"
	"testing"

	"go-uk-maps-import/database/types"
)

func TestNormalWords(t *testing.T) {
	for in, want := range map[string][]string{
		"Drake Street":                   {"drake", "street"},
		"St Mary's Gate":                 {"st", "marys", "gate"},
		"Ashton-under-Lyne":              {"ashton", "under", "lyne"},
		"Ystâd Ddiwydiannol":             {"ystad", "ddiwydiannol"},
		"Llanfair Caereinion (Llanfair)": {"llanfair", "caereinion", "llanfair"},
		"A58":                            {"a58"},
		"  ":                             nil,
		"Rhôs-on-Sea’s":                  {"rhos", "on", "seas"},
	} {
		if got := NormalWords(in); len(got) != len(want) || (len(want) > 0 && !reflect.DeepEqual(got, want)) {
			t.Errorf("NormalWords(%q) = %q, want %q", in, got, want)
		}
	}
}

// A street is found by its own words, and by its town's, district's and
// county's; a word in both its name and its place is its name's.
func TestNameWords(t *testing.T) {
	got := NameWords("Drake Street", "", "Rochdale", "Rochdale", "Greater Manchester")
	want := []NameWord{{"drake", true}, {"street", true}, {"rochdale", false}, {"greater", false}, {"manchester", false}}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("Drake Street's words %v, want %v", got, want)
	}

	got = NameWords("Rochdale", "", "", "Rochdale", "")
	if want := []NameWord{{"rochdale", true}}; !reflect.DeepEqual(got, want) {
		t.Errorf("Rochdale's words %v, want %v", got, want)
	}
}

// Settlements rank by size, then stations, then roads with their sections;
// postcodes and natural features are not kept.
func TestNameRanks(t *testing.T) {
	order := []string{"City", "Town", "Village", "Hamlet", "Suburban Area", "Railway Station", "Named Road", "Numbered Road"}
	for i := 1; i < len(order); i++ {
		if NameRank(order[i-1]) >= NameRank(order[i]) {
			t.Errorf("%s ranks %d, not before %s at %d", order[i-1], NameRank(order[i-1]), order[i], NameRank(order[i]))
		}
	}

	if NameRank("Section Of Named Road") != NameRank("Named Road") || NameRank("Section Of Numbered Road") != NameRank("Numbered Road") {
		t.Error("road sections should rank with their roads")
	}

	where := openNamesWhere()
	for _, lt := range []string{"Postcode", "Hill Or Mountain", "Inland Water", "Woodland Or Forest"} {
		if NameRank(lt) != 0 || strings.Contains(where, "'"+lt+"'") {
			t.Errorf("%s is kept", lt)
		}
	}

	if !strings.Contains(where, "'Named Road'") || !strings.Contains(where, "'Town'") {
		t.Errorf("where %s does not keep towns and roads", where)
	}
}

// Open Names' layers are each one table: names whole, and their words.
func TestOpenNames(t *testing.T) {
	p, ok := Get(OpenNames)
	if !ok {
		t.Fatal("no opennames product")
	}

	if p.Download.Product != "OpenNames" || p.Download.Format != "GeoPackage" || p.Download.Area != "GB" {
		t.Errorf("download %+v, want the GB GeoPackage", p.Download)
	}

	storage := map[string]Storage{}
	for _, l := range p.Layers {
		storage[l.Name] = l.Storage

		if l.Table != "named_place" || l.Where != openNamesWhere() {
			t.Errorf("%s: table %q where %q", l.Name, l.Table, l.Where)
		}
	}

	if want := map[string]Storage{"opennames_name": Single, "opennames_word": Words}; !reflect.DeepEqual(storage, want) {
		t.Errorf("layers %v, want %v", storage, want)
	}

	single := SingleLayers([]Product{p})
	types.SetSingle(single)
	t.Cleanup(func() { types.SetSingle(nil) })

	for _, l := range single {
		if sq := types.Squares(l); !reflect.DeepEqual(sq, []string{types.SingleSquare}) {
			t.Errorf("%s has tables %v, want only %s", l, sq, types.SingleSquare)
		}
	}

	if sq := types.Squares("openrivers_watercourse_link"); len(sq) < 50 {
		t.Errorf("a map layer has %d tables, want one per 100 km square", len(sq))
	}

	for _, l := range p.Layers {
		var names []string
		for _, ix := range types.TableIndexes(l.Columns()) {
			names = append(names, ix.Name)
		}

		want := []string(nil)
		if l.Storage == Words {
			want = []string{"rank_word", "name_word"}
		}

		if !reflect.DeepEqual(names, want) {
			t.Errorf("%s has indexes %v, want %v", l.Name, names, want)
		}
	}
}

// A feature's word rows carry its id, rank class and whether each word is
// its name's; its name row, its name's normal form and rank class.
func TestNameAndWordRows(t *testing.T) {
	attrs := map[string]any{"name1": "Drake Street", "populated_place": "Rochdale", "district_borough": "Rochdale",
		"county_unitary": nil, "local_type": "Named Road"}

	rows := WordRows("osgb4000000009419578", attrs)
	if len(rows) != 3 {
		t.Fatalf("%d word rows, want drake, street, rochdale", len(rows))
	}

	if r := rows[2]; r["WORD"] != "rochdale" || r["IN_NAME"] != 0 || r["NAME_ID"] != "osgb4000000009419578" || r[nameRank] != 7 {
		t.Errorf("rochdale's row %v", r)
	}

	row := map[string]any{fieldName1: "St Mary's Gate", localType: "Named Road"}
	NameRow(row)

	if row[nameKey] != "st marys gate" || row[nameRank] != 7 {
		t.Errorf("name row %v", row)
	}
}
