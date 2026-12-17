package curriculum

import (
	"math"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// «Занятия» (ADR-104): which grammar topics could be reviewed after a class,
// judged from the learner's own free-text note. This is the deterministic half
// of the suggestion — it works with no model — and the fallback of the model
// half. Pure: no pack, no clock, no I/O. It ranks; it mints nothing.

// Match is one topic that the note touches.
type Match struct {
	Code  string
	Score float64
	// Terms are the note words (or suffixes like "-ban") that matched, best first.
	Terms []string
}

// Source weights: where in a topic's text a term was found.
const (
	wTitle  = 3.0
	wHint   = 3.0
	wHead   = 2.0
	wProse  = 1.0
	wSuffix = 2.0 // multiplies: a suffix token such as "-ban" is a strong signal
	// wTitlePhrase is added when the note names every content word of a
	// multi-word topic title («Прошедшее время»): a literal mention.
	wTitlePhrase = 12.0
)

// stemLen: words of this many runes or more are compared by their first
// stemLen runes, so Russian and Hungarian inflection does not hide a match.
const stemLen = 5

// cutoff drops matches far weaker than the best one.
const cutoff = 0.35

// suffixTFCap and suffixMinTF: a suffix counts for a topic by its mentions in
// the lesson, capped; fewer than suffixMinTF mentions (without title/hint) = none.
const (
	suffixTFCap = 6
	suffixMinTF = 3
)

var (
	suffixRe = regexp.MustCompile(`(?:^|[^\p{L}\p{N}])-([\p{L}]{1,6})`)
	headRe   = regexp.MustCompile(`(?m)^#+\s*(.+)$`)
)

// stop words: noise in a learner's note that says nothing about grammar.
var stop = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(`
		что как это мы мне они она оно его ней них где куда когда там тут ещё еще уже очень
		для при про над под без все всё был была были было быть есть нет так вот или тоже также
		сегодня вчера завтра занятие занятии занятия урок уроке урока учили учили учила учил учили
		изучали изучили изучил проходили прошли прошлись разбирали разобрали тема тему темы темой
		делали делал делала работали говорили говорил немного много потом сначала после перед
		the and was were that this with from have has had are for not but our one lesson class
		today yesterday learned learnt studied did we about some also then them they their
		and from into over under what when where which while would could should been being
		egy meg van volt nem hogy vagy mint azt ezt`) {
		m[w] = true
	}
	return m
}()

// hints are a few synonyms a learner uses in a note that the lesson prose does
// not carry in that form. Keyed by topic code; a code the pack lacks is ignored.
var hints = map[string][]string{
	"past-tense":           {"past", "прошедшее", "прошлом", "вчера", "tegnap", "-tam", "-tem", "-tunk", "-tünk"},
	"locative-grid":        {"локатив", "locative", "где", "куда", "откуда", "hol", "hova", "honnan", "места", "-ban", "-ben", "-ba", "-be", "-ból", "-ből", "-nál", "-nél", "-ról", "-ről"},
	"accusative":           {"accusative", "винительный", "-t", "-at", "-et", "-ot", "-öt"},
	"dative":               {"dative", "дательный", "-nak", "-nek", "кому"},
	"instrumental":         {"instrumental", "творительный", "-val", "-vel", "с кем"},
	"possessive":           {"possessive", "притяжательные", "мой", "моя", "-m", "-d"},
	"plural":               {"plural", "множественное", "-k"},
	"present-indefinite":   {"present", "настоящее", "спряжение", "conjugation"},
	"definite-conjugation": {"definite", "определённое", "определенное"},
	"conditional":          {"conditional", "условное", "-na", "-ne", "-nék"},
	"imperative":           {"imperative", "повелительное", "-j"},
	"numerals":             {"numbers", "числа", "числительные", "счёт", "счет"},
	"time-and-date":        {"time", "date", "время", "дата", "часы", "часов", "месяц", "дни"},
	"postpositions":        {"postposition", "послелоги", "alatt", "mellett", "előtt"},
	"comparison":           {"comparative", "сравнение", "сравнительная", "-bb"},
	"preverbs":             {"preverb", "приставки", "meg", "fel", "le", "ki", "be"},
	"potential":            {"can", "мочь", "-hat", "-het"},
	"questions-negation":   {"question", "negation", "вопрос", "вопросы", "отрицание", "nem", "-e"},
	"vowel-harmony":        {"harmony", "гармония", "гласных"},
}

type stemmed struct {
	key  string
	text string // a representative surface form for reporting
}

func stemOf(w string) string {
	r := []rune(w)
	if len(r) > stemLen {
		return string(r[:stemLen])
	}
	return w
}

// words splits text into lowercase letter runs; a suffix like "-ban" is kept
// as its own token "-ban". Stop words and words under three runes are dropped.
func words(text string) []stemmed {
	text = strings.ToLower(text)
	var out []stemmed
	for _, m := range suffixRe.FindAllStringSubmatch(text, -1) {
		out = append(out, stemmed{key: "-" + m[1], text: "-" + m[1]})
	}
	// The letters of "-ban" are not also the word "ban".
	text = suffixRe.ReplaceAllString(text, " ")
	for _, w := range strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) }) {
		if len([]rune(w)) < 3 || stop[w] {
			continue
		}
		out = append(out, stemmed{key: stemOf(w), text: w})
	}
	return out
}

// topicIndex maps stem -> best weight for one topic. A suffix token counts by
// how much the topic talks about it: one passing mention in prose is weak, a
// suffix named in the title or hints, or repeated through the lesson, is strong.
func topicIndex(t Topic) (map[string]float64, map[string]bool) {
	idx := map[string]float64{}
	tf := map[string]int{}
	owned := map[string]bool{}
	add := func(text string, w float64) {
		for _, s := range words(text) {
			if strings.HasPrefix(s.key, "-") {
				tf[s.key]++
				continue
			}
			if w > idx[s.key] {
				idx[s.key] = w
			}
		}
	}
	strong := func(text string) {
		for _, s := range words(text) {
			if strings.HasPrefix(s.key, "-") {
				tf[s.key] += suffixTFCap
				owned[s.key] = true
			}
		}
	}
	add(t.Code, wTitle)
	add(t.TitleRU, wTitle)
	add(t.TitleEN, wTitle)
	strong(t.TitleRU + " " + t.TitleEN)
	for _, h := range hints[t.Code] {
		// Hints are already normal forms; tokenise them the same way.
		add(" "+h, wHint)
		strong(" " + h)
	}
	for _, ex := range []string{t.ExplainRU, t.ExplainEN} {
		for _, m := range headRe.FindAllStringSubmatch(ex, -1) {
			add(m[1], wHead)
		}
		add(ex, wProse)
	}
	for k, n := range tf {
		if n > suffixTFCap {
			n = suffixTFCap
		}
		if n < suffixMinTF {
			continue // a passing mention teaches nothing
		}
		idx[k] = float64(n) / suffixTFCap
	}
	return idx, owned
}

// titleCoverage is the share of a title's content words found in the note.
// A title of two or more words that the note names in full is a literal topic
// mention and earns a strong bonus; a partial hit earns nothing here (the
// single-word weight already counts it).
func titleBonus(noteKeys map[string]bool, t Topic) float64 {
	best := 0.0
	for _, title := range []string{t.TitleRU, t.TitleEN} {
		var ks []string
		seen := map[string]bool{}
		for _, w := range words(title) {
			if strings.HasPrefix(w.key, "-") || seen[w.key] {
				continue
			}
			seen[w.key] = true
			ks = append(ks, w.key)
		}
		if len(ks) < 2 {
			continue
		}
		all := true
		for _, k := range ks {
			if !noteKeys[k] {
				all = false
				break
			}
		}
		if all {
			best = wTitlePhrase
		}
	}
	return best
}

// RankTopics ranks topics by how well their title, headings, hints and lesson
// prose match the note, best first, at most limit of them. Ties break by teach
// order, then code, so the answer is stable. An empty note, a note made only of
// stop words, or one that matches nothing returns nil. Codes returned are always
// from topics.
func RankTopics(note string, topics []Topic, limit int) []Match {
	if limit <= 0 || len(topics) == 0 {
		return nil
	}
	noteWords := words(note)
	if len(noteWords) == 0 {
		return nil
	}
	indexes := make([]map[string]float64, len(topics))
	owned := make([]map[string]bool, len(topics))
	owners := map[string]bool{} // suffixes some topic names in its title or hints
	df := map[string]int{}
	for i, t := range topics {
		indexes[i], owned[i] = topicIndex(t)
		for k := range owned[i] {
			owners[k] = true
		}
	}
	// A suffix that some topic is about is credited to those topics only; the
	// lessons that merely use it in an example earn nothing for it.
	for i := range indexes {
		for k := range indexes[i] {
			if strings.HasPrefix(k, "-") && owners[k] && !owned[i][k] {
				delete(indexes[i], k)
			}
		}
	}
	for i := range topics {
		for k := range indexes[i] {
			df[k]++
		}
	}
	n := float64(len(topics))
	// Distinct stems of the note, with one surface form each.
	seen := map[string]string{}
	var order []string
	for _, w := range noteWords {
		if _, ok := seen[w.key]; !ok {
			seen[w.key] = w.text
			order = append(order, w.key)
		}
	}

	noteKeys := map[string]bool{}
	for _, k := range order {
		noteKeys[k] = true
	}

	type scored struct {
		i     int
		score float64
		terms map[string]float64
	}
	var all []scored
	for i, idx := range indexes {
		sc := scored{i: i, terms: map[string]float64{}}
		for _, k := range order {
			w, ok := idx[k]
			if !ok {
				continue
			}
			s := w * math.Log(1+n/float64(df[k]))
			if strings.HasPrefix(k, "-") {
				s *= wSuffix
			}
			sc.score += s
			sc.terms[seen[k]] = s
		}
		if sc.score > 0 {
			sc.score += titleBonus(noteKeys, topics[i])
			all = append(all, sc)
		}
	}
	if len(all) == 0 {
		return nil
	}
	sort.SliceStable(all, func(a, b int) bool {
		if all[a].score != all[b].score {
			return all[a].score > all[b].score
		}
		ta, tb := topics[all[a].i], topics[all[b].i]
		if ta.TeachOrder != tb.TeachOrder {
			return ta.TeachOrder < tb.TeachOrder
		}
		return ta.Code < tb.Code
	})
	floor := all[0].score * cutoff
	var out []Match
	for _, sc := range all {
		if len(out) >= limit || sc.score < floor {
			break
		}
		terms := make([]string, 0, len(sc.terms))
		for t := range sc.terms {
			terms = append(terms, t)
		}
		sort.Slice(terms, func(a, b int) bool {
			if sc.terms[terms[a]] != sc.terms[terms[b]] {
				return sc.terms[terms[a]] > sc.terms[terms[b]]
			}
			return terms[a] < terms[b]
		})
		out = append(out, Match{Code: topics[sc.i].Code, Score: sc.score, Terms: terms})
	}
	return out
}
