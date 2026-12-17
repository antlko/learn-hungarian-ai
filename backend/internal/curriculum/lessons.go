package curriculum

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sync"
)

// The lesson prose (ADR-103) is NOT read from the pack: it ships inside the binary
// as one committed JSON file (exported from langpack/pipeline/lessons.py by
// `make lessons`) and overrides grammar_topic.explain_md_* at read time. A pack
// that predates a lesson rewrite, however old, therefore still teaches the current
// text. Codes missing from the catalogue keep the pack's text.

//go:embed lessons.json
var embeddedLessons []byte

// LessonsFormat is the only catalogue format this code reads.
const LessonsFormat = 1

// Lesson is one topic's prose in both interface languages.
type Lesson struct {
	RU string `json:"ru"`
	EN string `json:"en"`
}

// Lessons maps a topic code to its prose.
type Lessons map[string]Lesson

type lessonsFile struct {
	Version int     `json:"version"`
	Lessons Lessons `json:"lessons"`
}

// ParseLessons decodes and validates a catalogue.
func ParseLessons(raw []byte) (Lessons, error) {
	var f lessonsFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("lessons catalogue: %w", err)
	}
	if f.Version != LessonsFormat {
		return nil, fmt.Errorf("lessons catalogue: format %d, want %d", f.Version, LessonsFormat)
	}
	if len(f.Lessons) == 0 {
		return nil, fmt.Errorf("lessons catalogue is empty")
	}
	for code, l := range f.Lessons {
		if l.RU == "" || l.EN == "" {
			return nil, fmt.Errorf("lessons catalogue: %q lacks a ru or en text", code)
		}
	}
	return f.Lessons, nil
}

var (
	defaultOnce    sync.Once
	defaultLessons Lessons
	defaultErr     error
)

// DefaultLessons is the embedded catalogue, parsed once. A malformed file is a
// build defect: Load fails with it instead of silently teaching stale text.
func DefaultLessons() (Lessons, error) {
	defaultOnce.Do(func() { defaultLessons, defaultErr = ParseLessons(embeddedLessons) })
	return defaultLessons, defaultErr
}

// overlayLessons returns topics with the catalogue's prose replacing the pack's.
// Pure: the input slice is not modified.
func overlayLessons(topics []Topic, l Lessons) []Topic {
	out := make([]Topic, len(topics))
	for i, t := range topics {
		if x, ok := l[t.Code]; ok {
			t.ExplainRU, t.ExplainEN = x.RU, x.EN
		}
		out[i] = t
	}
	return out
}
