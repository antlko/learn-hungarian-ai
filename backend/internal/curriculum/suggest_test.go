package curriculum

import (
	"sort"
	"testing"
)

// realTopics is the starter curriculum's titles with the embedded lesson prose.
func realTopics(t *testing.T) []Topic {
	t.Helper()
	ls, err := DefaultLessons()
	if err != nil {
		t.Fatal(err)
	}
	titles := map[string][3]any{
		"orthography":             {"Алфавит и чтение", "Alphabet and reading", 10},
		"vowel-harmony":           {"Гармония гласных", "Vowel harmony", 20},
		"politeness":              {"Вежливость: te / ön / maga", "Politeness: te / ön / maga", 30},
		"van-nincs":               {"van / nincs, простое предложение", "van / nincs, the simple sentence", 40},
		"present-indefinite":      {"Настоящее время, неопределённое спряжение", "Present tense, indefinite conjugation", 50},
		"questions-negation":      {"Вопросы и отрицание", "Questions and negation", 55},
		"plural":                  {"Множественное число", "The plural", 60},
		"numerals":                {"Числительные и счёт", "Numerals and counting", 65},
		"accusative":              {"Винительный падеж", "The accusative", 70},
		"pronouns-demonstratives": {"Местоимения и ez / az", "Pronouns and ez / az", 75},
		"locative-grid":           {"Локативная система: 9 клеток", "The locative system: nine cells", 80},
		"dative":                  {"Дательный падеж и обладание", "The dative and possession", 90},
		"possessive":              {"Притяжательные суффиксы", "Possessive suffixes", 100},
		"past-tense":              {"Прошедшее время", "The past tense", 110},
		"postpositions":           {"Послелоги: alatt, mellett, előtt…", "Postpositions: alatt, mellett, előtt…", 115},
		"definite-conjugation":    {"Определённое спряжение", "The definite conjugation", 120},
		"time-and-date":           {"Время и дата", "Time and the date", 125},
		"lak-lek":                 {"Форма -lak/-lek (я тебя)", "The -lak/-lek form (I ... you)", 130},
		"infinitive":              {"Инфинитив с личными окончаниями", "The infinitive with personal endings", 140},
		"potential":               {"Потенциалис -hat/-het", "The potential -hat/-het", 150},
		"instrumental":            {"Инструменталис и ассимиляция v", "The instrumental and v-assimilation", 160},
		"comparison":              {"Степени сравнения", "Comparison", 170},
		"preverbs":                {"Глагольные приставки", "Preverbs (igekötők)", 180},
		"conditional":             {"Условное наклонение", "The conditional", 190},
		"stem-alternation":        {"Чередование основ", "Stem alternation", 200},
		"imperative":              {"Повелительное наклонение", "The imperative", 210},
		"participles":             {"Причастия", "Participles", 220},
		"remaining-cases":         {"Остальные падежи", "The remaining cases", 230},
		"causative":               {"Каузатив", "The causative", 240},
		"converb":                 {"Деепричастие", "The converb", 250},
		"iterative":               {"Многократность -gat/-get", "The frequentative -gat/-get", 260},
		"focus-word-order":        {"Порядок слов и фокус", "Word order and focus", 270},
		"register":                {"Регистры и стиль", "Register and style", 280},
	}
	var out []Topic
	codes := make([]string, 0, len(ls))
	for c := range ls {
		codes = append(codes, c)
	}
	sort.Strings(codes)
	for i, c := range codes {
		tp := Topic{Code: c, TitleRU: c, TitleEN: c, ExplainRU: ls[c].RU, ExplainEN: ls[c].EN, TeachOrder: 1000 + i}
		if x, ok := titles[c]; ok {
			tp.TitleRU, tp.TitleEN, tp.TeachOrder = x[0].(string), x[1].(string), x[2].(int)
		}
		out = append(out, tp)
	}
	return out
}

func TestRankTopics(t *testing.T) {
	topics := realTopics(t)
	valid := map[string]bool{}
	for _, tp := range topics {
		valid[tp.Code] = true
	}
	cases := []struct {
		name, note string
		top        string // wanted first code; "" = nothing at all
		inTop3     string
	}{
		{"ru locative suffixes", "Сегодня учили суффиксы места: -ban, -ben, -ba, -be — где, куда, откуда", "locative-grid", ""},
		{"ru locative word", "Разбирали локативную систему, внутри и на поверхности", "locative-grid", ""},
		{"hu past verb", "Tegnap találkoztunk a barátommal és beszélgettünk", "", "past-tense"},
		{"ru past", "Прошедшее время: olvastam, találkoztunk, мы встретились", "past-tense", ""},
		{"en past", "We learned the past tense and talked about yesterday", "past-tense", ""},
		{"en plural", "Today we did the plural: -k and -ok", "", "plural"},
		{"empty", "", "", ""},
		{"blank", "   \n\t ", "", ""},
		{"stop words only", "Сегодня мы учили это и что-то ещё, the lesson today", "", ""},
		{"gibberish", "qzxv wjkl", "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := RankTopics(c.note, topics, 5)
			if len(got) > 5 {
				t.Fatalf("returned %d > limit", len(got))
			}
			seen := map[string]bool{}
			for _, m := range got {
				if !valid[m.Code] {
					t.Errorf("invented code %q", m.Code)
				}
				if seen[m.Code] {
					t.Errorf("duplicate code %q", m.Code)
				}
				seen[m.Code] = true
				if len(m.Terms) == 0 || m.Score <= 0 {
					t.Errorf("match without evidence: %+v", m)
				}
			}
			empty := c.top == "" && c.inTop3 == ""
			if empty {
				if len(got) != 0 {
					t.Fatalf("want nothing, got %+v", got)
				}
				return
			}
			if len(got) == 0 {
				t.Fatalf("no match for %q", c.note)
			}
			if c.top != "" && got[0].Code != c.top {
				t.Errorf("top = %s (%+v), want %s", got[0].Code, got, c.top)
			}
			if c.inTop3 != "" {
				ok := false
				for i := 0; i < len(got) && i < 3; i++ {
					ok = ok || got[i].Code == c.inTop3
				}
				if !ok {
					t.Errorf("%s not in top 3: %+v", c.inTop3, got)
				}
			}
		})
	}
}

func TestRankTopicsStableAndBounded(t *testing.T) {
	topics := realTopics(t)
	a := RankTopics("суффиксы падеж", topics, 3)
	b := RankTopics("суффиксы падеж", topics, 3)
	if len(a) > 3 || len(a) != len(b) {
		t.Fatalf("limit/stability: %d vs %d", len(a), len(b))
	}
	for i := range a {
		if a[i].Code != b[i].Code {
			t.Errorf("unstable order at %d", i)
		}
	}
	if RankTopics("падеж", topics, 0) != nil || RankTopics("падеж", nil, 5) != nil {
		t.Error("limit 0 / no topics must return nil")
	}
}

// The browser-test note against the real titles: the literal title phrase wins,
// the suffixes go to the topics that teach them, and noise is dropped.
func TestRankTopicsRealNote(t *testing.T) {
	topics := realTopics(t)
	got := RankTopics("Сегодня разбирали -ban и -ben, где в доме и на столе. Ещё прошедшее время.", topics, 5)
	pos := map[string]int{}
	for i, m := range got {
		pos[m.Code] = i
		for _, term := range m.Terms {
			if term == "ban" || term == "ben" {
				t.Errorf("%s: suffix letters counted as a word: %v", m.Code, m.Terms)
			}
		}
	}
	if i, ok := pos["past-tense"]; !ok || i > 1 {
		t.Errorf("past-tense not in top 2: %+v", got)
	}
	if i, ok := pos["locative-grid"]; !ok || i > 1 {
		t.Errorf("locative-grid not in top 2: %+v", got)
	}
	if i, ok := pos["remaining-cases"]; ok && i <= 2 {
		t.Errorf("remaining-cases in top 3: %+v", got)
	}
	for _, m := range got[1:] {
		if m.Score < got[0].Score*cutoff {
			t.Errorf("noise kept: %+v", m)
		}
	}
	t.Logf("%+v", got)
}
