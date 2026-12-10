// Package exam is the embedded catalogue behind «Подготовка к экзамену»
// (ADR-096): twenty oral-exam tickets for the language exam and six topics of
// the cultural knowledge exam, plus a short, honest note on how each exam is
// run. The content is authored, validated here on load, and read-only; the
// learner's progress lives in the exam_progress table. Nothing in this package
// touches the database, a card or a schedule.
package exam

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strings"
	"sync"
)

//go:embed topics/*.json culture/*.json formats.json
var content embed.FS

// Tracks the learner can prepare.
const (
	TrackLanguage = "language"
	TrackCulture  = "culture"
)

// Text is a title in the three languages the catalogue carries.
type Text struct {
	Hu string `json:"hu,omitempty"`
	Ru string `json:"ru"`
	En string `json:"en"`
}

// Pair is a short Hungarian line with its Russian translation.
type Pair struct {
	Hu string `json:"hu"`
	Ru string `json:"ru"`
}

// Localized is a note in the two interface languages.
type Localized struct {
	Ru string `json:"ru"`
	En string `json:"en"`
}

// Question is one oral-exam question at a level (B1 or B2).
type Question struct {
	Level string `json:"level"`
	Hu    string `json:"hu"`
	Ru    string `json:"ru"`
}

// VocabItem is a dictionary form with a worked example.
type VocabItem struct {
	Hu    string `json:"hu"`
	Ru    string `json:"ru"`
	En    string `json:"en"`
	Ex    string `json:"ex"`
	ExRu  string `json:"exRu"`
	Level string `json:"level"`
}

// Answer is a model monologue at one level with its memory hooks.
type Answer struct {
	Level   string `json:"level"`
	Hu      string `json:"hu"`
	Ru      string `json:"ru"`
	Outline []Pair `json:"outline"`
}

// Tips are short exam tips in the two interface languages.
type Tips struct {
	Ru []string `json:"ru"`
	En []string `json:"en"`
}

// Topic is one oral-exam ticket of the language track.
type Topic struct {
	Code      string      `json:"code"`
	Order     int         `json:"order"`
	Title     Text        `json:"title"`
	Hint      Localized   `json:"hint"`
	Questions []Question  `json:"questions"`
	Vocab     []VocabItem `json:"vocab"`
	Phrases   []Pair      `json:"phrases"`
	Answers   []Answer    `json:"answers"`
	Tips      Tips        `json:"tips"`
}

// Option is one answer choice of a culture quiz question.
type Option struct {
	Hu string `json:"hu"`
	Ru string `json:"ru"`
}

// QuizQuestion is a multiple-choice question in Hungarian with one right option.
type QuizQuestion struct {
	Q       Pair      `json:"q"`
	Options []Option  `json:"options"`
	Answer  int       `json:"answer"`
	Explain Localized `json:"explain"`
}

// TimelineEntry is one dated milestone.
type TimelineEntry struct {
	Year string `json:"year"`
	Hu   string `json:"hu"`
	Ru   string `json:"ru"`
}

// CultureTopic is one of the six topics of the cultural knowledge exam.
type CultureTopic struct {
	Code      string          `json:"code"`
	Order     int             `json:"order"`
	Title     Text            `json:"title"`
	Summary   Localized       `json:"summary"`
	Facts     []Pair          `json:"facts"`
	Terms     []Pair          `json:"terms"`
	Timeline  []TimelineEntry `json:"timeline"`
	Quiz      []QuizQuestion  `json:"quiz"`
	Mnemonics []string        `json:"mnemonics"`
}

// Point is one line of the "how the exam goes" note. Verified is false for
// every figure that comes from third-party sites rather than the organiser.
type Point struct {
	Ru       string `json:"ru"`
	En       string `json:"en"`
	Verified bool   `json:"verified"`
}

// Link is an official page the learner should check.
type Link struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

// Format describes one exam honestly.
type Format struct {
	Title  Localized `json:"title"`
	Points []Point   `json:"points"`
	Note   Localized `json:"note"`
	Links  []Link    `json:"links"`
}

// Formats is the exam-format note of both tracks.
type Formats struct {
	Language Format `json:"language"`
	Culture  Format `json:"culture"`
}

// Catalogue is everything the package embeds, validated and sorted by order.
type Catalogue struct {
	Language []Topic
	Culture  []CultureTopic
	Formats  Formats
}

// Language returns a language topic by code.
func (c *Catalogue) LanguageTopic(code string) (Topic, bool) {
	for _, t := range c.Language {
		if t.Code == code {
			return t, true
		}
	}
	return Topic{}, false
}

// CultureTopic returns a culture topic by code.
func (c *Catalogue) CultureTopic(code string) (CultureTopic, bool) {
	for _, t := range c.Culture {
		if t.Code == code {
			return t, true
		}
	}
	return CultureTopic{}, false
}

var (
	once sync.Once
	cat  *Catalogue
	lerr error
)

// Load returns the embedded catalogue, validated once.
func Load() (*Catalogue, error) {
	once.Do(func() { cat, lerr = Parse(content) })
	return cat, lerr
}

var codeRe = regexp.MustCompile(`^[a-z][a-z-]*$`)

// Parse reads and validates a catalogue laid out like the embedded one. A
// malformed file is a build defect, so every problem names the file.
func Parse(fsys fs.FS) (*Catalogue, error) {
	c := &Catalogue{}
	langFiles, err := fs.Glob(fsys, "topics/*.json")
	if err != nil {
		return nil, err
	}
	cultFiles, err := fs.Glob(fsys, "culture/*.json")
	if err != nil {
		return nil, err
	}
	if len(langFiles) == 0 || len(cultFiles) == 0 {
		return nil, fmt.Errorf("exam: no topics found (language %d, culture %d)", len(langFiles), len(cultFiles))
	}
	seen := map[string]bool{}
	orders := map[int]bool{}
	for _, f := range langFiles {
		var t Topic
		if err := decode(fsys, f, &t); err != nil {
			return nil, err
		}
		if err := t.validate(f); err != nil {
			return nil, err
		}
		if seen[t.Code] || orders[t.Order] {
			return nil, fmt.Errorf("exam: %s: duplicate code or order", f)
		}
		seen[t.Code], orders[t.Order] = true, true
		c.Language = append(c.Language, t)
	}
	seen, orders = map[string]bool{}, map[int]bool{}
	for _, f := range cultFiles {
		var t CultureTopic
		if err := decode(fsys, f, &t); err != nil {
			return nil, err
		}
		if err := t.validate(f); err != nil {
			return nil, err
		}
		if seen[t.Code] || orders[t.Order] {
			return nil, fmt.Errorf("exam: %s: duplicate code or order", f)
		}
		seen[t.Code], orders[t.Order] = true, true
		c.Culture = append(c.Culture, t)
	}
	if err := decode(fsys, "formats.json", &c.Formats); err != nil {
		return nil, err
	}
	if err := c.Formats.validate(); err != nil {
		return nil, err
	}
	sort.Slice(c.Language, func(i, j int) bool { return c.Language[i].Order < c.Language[j].Order })
	sort.Slice(c.Culture, func(i, j int) bool { return c.Culture[i].Order < c.Culture[j].Order })
	return c, nil
}

func decode(fsys fs.FS, name string, v any) error {
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return fmt.Errorf("exam: %w", err)
	}
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("exam: %s: %w", name, err)
	}
	return nil
}

func blank(s string) bool { return strings.TrimSpace(s) == "" }

func checkCode(file, code string, order int) error {
	base := strings.TrimSuffix(path.Base(file), ".json")
	switch {
	case !codeRe.MatchString(code):
		return fmt.Errorf("exam: %s: bad code %q", file, code)
	case code != base:
		return fmt.Errorf("exam: %s: code %q differs from the file name", file, code)
	case order < 1:
		return fmt.Errorf("exam: %s: order must be positive", file)
	}
	return nil
}

func (t Topic) validate(file string) error {
	if err := checkCode(file, t.Code, t.Order); err != nil {
		return err
	}
	bad := func(format string, a ...any) error {
		return fmt.Errorf("exam: %s: "+format, append([]any{file}, a...)...)
	}
	if blank(t.Title.Hu) || blank(t.Title.Ru) || blank(t.Title.En) {
		return bad("title needs hu, ru and en")
	}
	if blank(t.Hint.Ru) || blank(t.Hint.En) {
		return bad("hint needs ru and en")
	}
	perLevel := map[string]int{}
	for i, q := range t.Questions {
		if (q.Level != "B1" && q.Level != "B2") || blank(q.Hu) || blank(q.Ru) {
			return bad("question #%d is malformed", i+1)
		}
		perLevel[q.Level]++
	}
	if len(t.Questions) != 8 || perLevel["B1"] != 4 || perLevel["B2"] != 4 {
		return bad("want 4 B1 + 4 B2 questions, got %d", len(t.Questions))
	}
	if len(t.Vocab) != 24 {
		return bad("want 24 vocab items, got %d", len(t.Vocab))
	}
	for i, v := range t.Vocab {
		if blank(v.Hu) || blank(v.Ru) || blank(v.En) || blank(v.Ex) || blank(v.ExRu) || (v.Level != "B1" && v.Level != "B2") {
			return bad("vocab #%d is malformed", i+1)
		}
	}
	if len(t.Phrases) != 10 {
		return bad("want 10 phrases, got %d", len(t.Phrases))
	}
	for i, p := range t.Phrases {
		if blank(p.Hu) || blank(p.Ru) {
			return bad("phrase #%d is malformed", i+1)
		}
	}
	if len(t.Answers) != 2 || t.Answers[0].Level != "B1" || t.Answers[1].Level != "B2" {
		return bad("want exactly two answers, B1 then B2")
	}
	for _, a := range t.Answers {
		if blank(a.Hu) || blank(a.Ru) {
			return bad("%s answer needs hu and ru text", a.Level)
		}
		if len(a.Outline) < 6 || len(a.Outline) > 8 {
			return bad("%s outline has %d items, want 6-8", a.Level, len(a.Outline))
		}
		for _, o := range a.Outline {
			if blank(o.Hu) || blank(o.Ru) {
				return bad("%s outline has an empty cue", a.Level)
			}
		}
	}
	for _, tips := range [][]string{t.Tips.Ru, t.Tips.En} {
		if len(tips) < 2 || len(tips) > 4 {
			return bad("want 2-4 tips per language, got %d", len(tips))
		}
		for _, s := range tips {
			if blank(s) {
				return bad("empty tip")
			}
		}
	}
	return nil
}

func (t CultureTopic) validate(file string) error {
	if err := checkCode(file, t.Code, t.Order); err != nil {
		return err
	}
	bad := func(format string, a ...any) error {
		return fmt.Errorf("exam: %s: "+format, append([]any{file}, a...)...)
	}
	if blank(t.Title.Hu) || blank(t.Title.Ru) || blank(t.Title.En) {
		return bad("title needs hu, ru and en")
	}
	if blank(t.Summary.Ru) || blank(t.Summary.En) {
		return bad("summary needs ru and en")
	}
	if n := len(t.Facts); n < 20 || n > 60 {
		return bad("want 20-60 facts, got %d", n)
	}
	if n := len(t.Terms); n < 10 || n > 60 {
		return bad("want 10-60 terms, got %d", n)
	}
	for i, p := range append(append([]Pair{}, t.Facts...), t.Terms...) {
		if blank(p.Hu) || blank(p.Ru) {
			return bad("fact/term #%d is malformed", i+1)
		}
	}
	if t.Code == "history" && len(t.Timeline) < 20 {
		return bad("history needs a timeline of 20+ entries, got %d", len(t.Timeline))
	}
	for i, e := range t.Timeline {
		if blank(e.Year) || blank(e.Hu) || blank(e.Ru) {
			return bad("timeline #%d is malformed", i+1)
		}
	}
	if n := len(t.Quiz); n < 12 || n > 40 {
		return bad("want 12-40 quiz questions, got %d", n)
	}
	for i, q := range t.Quiz {
		if blank(q.Q.Hu) || blank(q.Q.Ru) || blank(q.Explain.Ru) {
			return bad("quiz #%d is malformed", i+1)
		}
		if len(q.Options) != 4 {
			return bad("quiz #%d has %d options, want 4", i+1, len(q.Options))
		}
		for _, o := range q.Options {
			if blank(o.Hu) {
				return bad("quiz #%d has an empty option", i+1)
			}
		}
		if q.Answer < 0 || q.Answer >= len(q.Options) {
			return bad("quiz #%d: answer %d out of range", i+1, q.Answer)
		}
	}
	return nil
}

func (f Format) validate(name string) error {
	if blank(f.Title.Ru) || blank(f.Title.En) || blank(f.Note.Ru) || blank(f.Note.En) {
		return fmt.Errorf("exam: formats.json: %s needs title and note in ru and en", name)
	}
	if len(f.Points) == 0 || len(f.Links) == 0 {
		return fmt.Errorf("exam: formats.json: %s needs points and links", name)
	}
	for _, p := range f.Points {
		if blank(p.Ru) || blank(p.En) {
			return fmt.Errorf("exam: formats.json: %s has a point without ru or en", name)
		}
	}
	for _, l := range f.Links {
		if blank(l.Label) || !strings.HasPrefix(l.URL, "https://") {
			return fmt.Errorf("exam: formats.json: %s has a bad link", name)
		}
	}
	return nil
}

func (f Formats) validate() error {
	if err := f.Language.validate("language"); err != nil {
		return err
	}
	return f.Culture.validate("culture")
}
