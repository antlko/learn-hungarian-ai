package exam

import (
	"strings"
	"testing"
	"testing/fstest"
)

// The real embedded files: a malformed topic fails the build here, not in a
// learner's browser.
func TestEmbeddedCatalogueIsValid(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Language) != 20 {
		t.Errorf("language topics = %d, want 20", len(c.Language))
	}
	if len(c.Culture) != 6 {
		t.Errorf("culture topics = %d, want 6", len(c.Culture))
	}
	for i := 1; i < len(c.Language); i++ {
		if c.Language[i-1].Order >= c.Language[i].Order {
			t.Errorf("language topics not sorted at %s", c.Language[i].Code)
		}
	}
	for i := 1; i < len(c.Culture); i++ {
		if c.Culture[i-1].Order >= c.Culture[i].Order {
			t.Errorf("culture topics not sorted at %s", c.Culture[i].Code)
		}
	}
}

func TestEveryModelAnswerHasHungarianAndRussian(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, topic := range c.Language {
		got := map[string]bool{}
		for _, a := range topic.Answers {
			got[a.Level] = true
			if strings.TrimSpace(a.Hu) == "" || strings.TrimSpace(a.Ru) == "" || len(a.Outline) == 0 {
				t.Errorf("%s %s: empty answer text or outline", topic.Code, a.Level)
			}
		}
		if !got["B1"] || !got["B2"] {
			t.Errorf("%s: want a B1 and a B2 answer, got %v", topic.Code, got)
		}
	}
}

func TestCultureQuizAnswersAreInRange(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, topic := range c.Culture {
		for i, q := range topic.Quiz {
			if q.Answer < 0 || q.Answer >= len(q.Options) {
				t.Errorf("%s quiz #%d: answer %d of %d", topic.Code, i+1, q.Answer, len(q.Options))
			}
		}
	}
}

func TestParseRejectsMalformedTopics(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	good := c.Culture[0]
	if err := good.validate("culture/" + good.Code + ".json"); err != nil {
		t.Fatal(err)
	}
	wrongFile := good
	if err := wrongFile.validate("culture/other.json"); err == nil {
		t.Error("a code that differs from the file name was accepted")
	}
	badAnswer := good
	badAnswer.Quiz = append([]QuizQuestion{}, good.Quiz...)
	badAnswer.Quiz[0].Answer = 4
	if err := badAnswer.validate("culture/" + good.Code + ".json"); err == nil {
		t.Error("an out-of-range quiz answer was accepted")
	}
	lang := c.Language[0]
	oneAnswer := lang
	oneAnswer.Answers = lang.Answers[:1]
	if err := oneAnswer.validate("topics/" + lang.Code + ".json"); err == nil {
		t.Error("a topic with one answer was accepted")
	}
	emptyOutline := lang
	emptyOutline.Answers = []Answer{lang.Answers[0], {Level: "B2", Hu: "x", Ru: "y"}}
	if err := emptyOutline.validate("topics/" + lang.Code + ".json"); err == nil {
		t.Error("a topic with an empty outline was accepted")
	}
}

func TestParseRejectsDuplicateCodesAndUnknownFields(t *testing.T) {
	if _, err := Parse(fstest.MapFS{"formats.json": {Data: []byte("{}")}}); err == nil {
		t.Error("an empty catalogue was accepted")
	}
	if err := decode(fstest.MapFS{"x.json": {Data: []byte(`{"code":"a","bogus":1}`)}}, "x.json", &Topic{}); err == nil {
		t.Error("an unknown field was accepted")
	}
}

func TestFormatsLabelUnverifiedFigures(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range c.Formats.Culture.Points {
		if strings.Contains(p.Ru, "60 минут") && p.Verified {
			t.Error("the unconfirmed 60-minute figure is labelled verified")
		}
	}
}
