package curriculum

import (
	"path/filepath"
	"testing"

	"tanulom/internal/lang"
)

func TestOverlayLessons(t *testing.T) {
	in := []Topic{{Code: "a", ExplainRU: "old", ExplainEN: "old"}, {Code: "b", ExplainRU: "keep", ExplainEN: "keep"}}
	out := overlayLessons(in, Lessons{"a": {RU: "новый", EN: "new"}, "zz": {RU: "x", EN: "x"}})
	if out[0].ExplainRU != "новый" || out[0].ExplainEN != "new" {
		t.Errorf("overlay must win: %+v", out[0])
	}
	if out[1].ExplainRU != "keep" {
		t.Errorf("a code missing from the catalogue keeps the pack text: %+v", out[1])
	}
	if in[0].ExplainRU != "old" {
		t.Error("overlay must not modify its input")
	}
}

func TestParseLessonsRejectsMalformed(t *testing.T) {
	for name, raw := range map[string]string{
		"not json": `{`,
		"version":  `{"version":2,"lessons":{"a":{"ru":"x","en":"y"}}}`,
		"empty":    `{"version":1,"lessons":{}}`,
		"no en":    `{"version":1,"lessons":{"a":{"ru":"x","en":""}}}`,
	} {
		if _, err := ParseLessons([]byte(raw)); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestEmbeddedLessonsParse(t *testing.T) {
	l, err := DefaultLessons()
	if err != nil {
		t.Fatal(err)
	}
	if len(l) < 33 {
		t.Errorf("catalogue has %d lessons, want >= 33", len(l))
	}
}

// A pack built before a lesson rewrite still teaches the binary's text.
func TestLoadOverlaysStalePackText(t *testing.T) {
	l, _ := DefaultLessons()
	var code string
	for c := range l {
		code = c
		break
	}
	d, err := Load(newTestPack(t, [][]any{{code, "", "", 10}}))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	got, ok := d.Topic(code)
	if !ok {
		t.Fatal("topic missing")
	}
	if got.ExplainRU != l[code].RU || got.ExplainEN != l[code].EN {
		t.Errorf("stale pack text leaked through: %q", got.ExplainRU)
	}
	d2, err := Load(newTestPack(t, [][]any{{"not-in-catalogue", "", "", 10}}))
	if err != nil {
		t.Fatal(err)
	}
	if g, _ := d2.Topic("not-in-catalogue"); g.ExplainRU != "ru" {
		t.Errorf("unknown code must keep the pack text, got %q", g.ExplainRU)
	}
}

// Every topic of the shipped starter pack has a catalogue entry (so no install
// can fall back to a stale pack text for a real topic).
func TestCatalogueCoversStarterPack(t *testing.T) {
	dir := t.TempDir()
	if _, _, err := lang.EnsurePack(dir); err != nil {
		t.Skipf("no starter pack: %v", err)
	}
	matches, _ := filepath.Glob(filepath.Join(dir, "langpack-*.sqlite"))
	if len(matches) == 0 {
		t.Skip("starter pack not installed under a known name")
	}
	p, err := lang.Open(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	l, _ := DefaultLessons()
	rows, err := p.DB().Query(`SELECT code FROM grammar_topic`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var c string
		_ = rows.Scan(&c)
		n++
		if _, ok := l[c]; !ok {
			t.Errorf("topic %q has no catalogue lesson", c)
		}
	}
	if n == 0 {
		t.Error("starter pack has no topics")
	}
}
