// Command eval measures the classification on eval/testset.jsonl through
// the app's own classifier, so the real prompt and schema are measured.
//
//	go run ./eval/cmd -model qwen3.5:9b -variant new
//
// The baseline variant asks with the prompt and schema of 0.3.0, before
// kind, period, places and topics, to see whether the new fields cost
// mood or family accuracy.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/praetorianer777/tagebuch/internal/ai"
	"github.com/praetorianer777/tagebuch/internal/category"
)

var moodOf = map[string]string{"positiv": "positive", "negativ": "negative", "informativ": "informative"}

type goldPerson struct {
	Optional bool `json:"optional"`
}

type gold struct {
	ID             int          `json:"id"`
	Text           string       `json:"text"`
	Mood           string       `json:"mood"`
	Family         bool         `json:"family"`
	Persons        []goldPerson `json:"persons"`
	Kind           any          `json:"kind"`
	Period         []string     `json:"period"`
	PeriodRange    []int        `json:"period_range"`
	Places         []string     `json:"places"`
	PlacesOptional []string     `json:"places_optional"`
	Topics         []string     `json:"topics"`
	TopicsOptional []string     `json:"topics_optional"`
}

func (g gold) kinds() []string {
	switch k := g.Kind.(type) {
	case string:
		return []string{k}
	case []any:
		var out []string
		for _, v := range k {
			out = append(out, v.(string))
		}
		return out
	}
	return nil
}

type row struct {
	ID       int       `json:"id"`
	Out      ai.Result `json:"out"`
	Secs     float64   `json:"secs"`
	MoodOK   bool      `json:"mood_ok"`
	FamilyOK bool      `json:"family_ok"`
	// PersonsOK: as many persons as the gold labels, optional ones aside.
	PersonsOK    bool     `json:"persons_ok"`
	KindOK       *bool    `json:"kind_ok,omitempty"`
	PeriodOK     *bool    `json:"period_ok,omitempty"`
	PeriodNear   *bool    `json:"period_near,omitempty"`
	PlacesTP     int      `json:"places_tp"`
	PlacesFP     []string `json:"places_fp,omitempty"`
	PlacesFN     []string `json:"places_fn,omitempty"`
	TopicsAny    *bool    `json:"topics_any,omitempty"`
	TopicsExact  *bool    `json:"topics_exact,omitempty"`
	ClassifyErrs string   `json:"error,omitempty"`
	// Raw is the model's answer before the classifier cleaned it up.
	Raw string `json:"raw,omitempty"`
}

// recorder keeps the last answer body, to see what the model said before
// invalid values were dropped.
type recorder struct{ last []byte }

func (rec *recorder) RoundTrip(req *http.Request) (*http.Response, error) {
	res, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		return res, err
	}
	body, err := io.ReadAll(res.Body)
	res.Body.Close()
	rec.last = body
	res.Body = io.NopCloser(bytes.NewReader(body))
	return res, err
}

func (rec *recorder) content() string {
	var a struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	_ = json.Unmarshal(rec.last, &a)
	if len(a.Choices) > 0 {
		return a.Choices[0].Message.Content
	}
	return a.Message.Content
}

type summary struct {
	N           int     `json:"n"`
	Mood        int     `json:"mood"`
	Family      int     `json:"family"`
	Persons     int     `json:"persons_count"`
	Kind        int     `json:"kind"`
	Period      int     `json:"period"`
	PeriodNear  int     `json:"period_near"`
	PlacesP     float64 `json:"places_precision"`
	PlacesR     float64 `json:"places_recall"`
	TopicsAny   int     `json:"topics_any"`
	TopicsExact int     `json:"topics_exact"`
	AvgSecs     float64 `json:"avg_secs"`
}

func ptr(b bool) *bool { return &b }

func lowerSet(list ...[]string) map[string]bool {
	m := map[string]bool{}
	for _, l := range list {
		for _, s := range l {
			m[strings.ToLower(s)] = true
		}
	}
	return m
}

func score(g gold, r *row, baseline bool) {
	r.MoodOK = r.Out.Mood == moodOf[g.Mood]
	r.FamilyOK = r.Out.Family == g.Family
	required := 0
	for _, p := range g.Persons {
		if !p.Optional {
			required++
		}
	}
	r.PersonsOK = len(r.Out.Persons) >= required && len(r.Out.Persons) <= len(g.Persons)
	if baseline {
		return
	}
	r.KindOK = ptr(slices.Contains(g.kinds(), r.Out.Kind))

	period := r.Out.Period
	ok := slices.Contains(g.Period, period)
	near := ok
	if !ok && period != "" && len(g.PeriodRange) == 2 {
		first, last, valid := category.PeriodYears(period)
		ok = valid && first >= g.PeriodRange[0] && last <= g.PeriodRange[1]
		near = valid && abs(first-g.PeriodRange[0]) <= 2
	}
	r.PeriodOK, r.PeriodNear = ptr(ok), ptr(near)

	want := lowerSet(g.Places)
	allowed := lowerSet(g.Places, g.PlacesOptional)
	found := map[string]bool{}
	for _, p := range r.Out.Places {
		k := strings.ToLower(p)
		switch {
		case want[k]:
			r.PlacesTP++
			found[k] = true
		case !allowed[k]:
			r.PlacesFP = append(r.PlacesFP, p)
		}
	}
	for _, p := range g.Places {
		if !found[strings.ToLower(p)] {
			r.PlacesFN = append(r.PlacesFN, p)
		}
	}

	any, exact := false, true
	for _, t := range r.Out.Topics {
		if slices.Contains(g.Topics, t) {
			any = true
		} else if !slices.Contains(g.TopicsOptional, t) {
			exact = false
		}
	}
	for _, t := range g.Topics {
		if !slices.Contains(r.Out.Topics, t) {
			exact = false
		}
	}
	r.TopicsAny, r.TopicsExact = ptr(any), ptr(exact)
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func summarize(rows []row) summary {
	s := summary{N: len(rows)}
	var tp, fp, fn int
	for _, r := range rows {
		count := func(n *int, b bool) {
			if b {
				*n++
			}
		}
		count(&s.Mood, r.MoodOK)
		count(&s.Family, r.FamilyOK)
		count(&s.Persons, r.PersonsOK)
		count(&s.Kind, r.KindOK != nil && *r.KindOK)
		count(&s.Period, r.PeriodOK != nil && *r.PeriodOK)
		count(&s.PeriodNear, r.PeriodNear != nil && *r.PeriodNear)
		count(&s.TopicsAny, r.TopicsAny != nil && *r.TopicsAny)
		count(&s.TopicsExact, r.TopicsExact != nil && *r.TopicsExact)
		tp += r.PlacesTP
		fp += len(r.PlacesFP)
		fn += len(r.PlacesFN)
		s.AvgSecs += r.Secs / float64(len(rows))
	}
	if tp+fp > 0 {
		s.PlacesP = float64(tp) / float64(tp+fp)
	}
	if tp+fn > 0 {
		s.PlacesR = float64(tp) / float64(tp+fn)
	}
	return s
}

func main() {
	url := flag.String("url", "http://127.0.0.1:11434", "server URL")
	api := flag.String("api", ai.APIOllama, "ollama, or openai for an OpenAI-compatible server such as llama-server; its key comes from EVAL_LLM_KEY")
	model := flag.String("model", "qwen3.5:9b", "model")
	variant := flag.String("variant", "new", "new or baseline")
	dir := flag.String("dir", "eval", "directory of testset.jsonl and the results")
	only := flag.Int("id", 0, "only this entry")
	flag.Parse()

	f, err := os.Open(filepath.Join(*dir, "testset.jsonl"))
	if err != nil {
		log.Fatal(err)
	}
	var set []gold
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		if strings.TrimSpace(sc.Text()) == "" {
			continue
		}
		var g gold
		if err := json.Unmarshal(sc.Bytes(), &g); err != nil {
			log.Fatal(err)
		}
		if *only == 0 || g.ID == *only {
			set = append(set, g)
		}
	}
	f.Close()

	ctx := context.Background()
	rec := &recorder{}
	c := ai.Classifier{API: *api, URL: *url, Model: *model, Key: os.Getenv("EVAL_LLM_KEY"), Client: &http.Client{Transport: rec}}
	classify := c.Classify
	if *variant == "baseline" {
		if *api != ai.APIOllama {
			log.Fatal("the baseline variant only speaks Ollama's API")
		}
		classify = func(ctx context.Context, text string) (ai.Result, error) { return baseline(ctx, *url, *model, text) }
	}
	if _, err := classify(ctx, "Warmup."); err != nil {
		log.Fatal(err)
	}
	var rows []row
	for _, g := range set {
		start := time.Now()
		out, err := classify(ctx, g.Text)
		r := row{ID: g.ID, Out: out, Secs: time.Since(start).Seconds()}
		if *variant != "baseline" {
			r.Raw = rec.content()
		}
		if *only != 0 {
			fmt.Fprintln(os.Stderr, r.Raw)
		}
		if err != nil {
			r.ClassifyErrs = err.Error()
		}
		score(g, &r, *variant == "baseline")
		rows = append(rows, r)
		fmt.Fprintf(os.Stderr, "%2d %-11s %-6s %-6s %-22q %v %v\n", g.ID, out.Mood, out.Kind, fmt.Sprint(out.Family),
			out.Period, out.Places, out.Topics)
	}
	s := summarize(rows)
	fmt.Printf("%s %s: mood %d/%d family %d/%d persons %d/%d", *model, *variant, s.Mood, s.N, s.Family, s.N,
		s.Persons, s.N)
	if *variant != "baseline" {
		fmt.Printf(" kind %d/%d period %d/%d (±2y %d) places P%.2f R%.2f topics any %d exact %d", s.Kind, s.N,
			s.Period, s.N, s.PeriodNear, s.PlacesP, s.PlacesR, s.TopicsAny, s.TopicsExact)
	}
	fmt.Printf(" avg %.2fs\n", s.AvgSecs)
	if *only != 0 {
		return
	}
	name := filepath.Join(*dir, "results_categories_"+strings.ReplaceAll(*model, ":", "_")+".json")
	all := map[string]any{}
	if b, err := os.ReadFile(name); err == nil {
		_ = json.Unmarshal(b, &all)
	}
	all[*variant] = map[string]any{"summary": s, "rows": rows}
	b, _ := json.MarshalIndent(all, "", " ")
	if err := os.WriteFile(name, b, 0o644); err != nil {
		log.Fatal(err)
	}
}

const baselinePrompt = `You classify spoken diary entries. The speaker is "I". The entry may be in any language.

title – a short heading for the entry, at most six words, in the language of the entry.

mood – which feeling prevails:
- positive: a pleasant, happy or relieving experience
- negative: a stressful, sad, annoying or frightening experience
- informative: factual information or a note for later, without a clear feeling

family – does the entry concern the speaker's own family (including ancestors and the family's pets)? Friends, colleagues, neighbours and bosses do not count.

persons – every mentioned family member and family pet, once each. Friends, colleagues, neighbours, doctors and club mates do NOT belong here.
- mention: the mention exactly as in the text, with the kinship word, e.g. "Tante Inge", "Opa", "meine Frau", "my wife", "Grandpa Joe", "our dog Max"
- name: the first name if the text gives it, otherwise null

Entry:
`

var baselineSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"title":  map[string]any{"type": "string"},
		"mood":   map[string]any{"type": "string", "enum": []string{"positive", "negative", "informative"}},
		"family": map[string]any{"type": "boolean"},
		"persons": map[string]any{
			"type": "array",
			"items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"mention": map[string]any{"type": "string"},
					"name":    map[string]any{"type": []string{"string", "null"}},
				},
				"required":             []string{"mention", "name"},
				"additionalProperties": false,
			},
		},
	},
	"required":             []string{"title", "mood", "family", "persons"},
	"additionalProperties": false,
}

func baseline(ctx context.Context, url, model, text string) (ai.Result, error) {
	body, _ := json.Marshal(map[string]any{
		"model":      model,
		"messages":   []map[string]string{{"role": "user", "content": baselinePrompt + text}},
		"format":     baselineSchema,
		"stream":     false,
		"think":      false,
		"keep_alive": "5m",
		"options":    map[string]any{"temperature": 0},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return ai.Result{}, err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return ai.Result{}, err
	}
	defer res.Body.Close()
	var answer struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}
	if err := json.NewDecoder(res.Body).Decode(&answer); err != nil {
		return ai.Result{}, err
	}
	var out struct {
		Title   string       `json:"title"`
		Mood    string       `json:"mood"`
		Family  bool         `json:"family"`
		Persons []ai.Mention `json:"persons"`
	}
	err = json.Unmarshal([]byte(answer.Message.Content), &out)
	return ai.Result{Title: out.Title, Mood: out.Mood, Family: out.Family, Persons: out.Persons}, err
}
