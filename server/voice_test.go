package main

import "testing"

func TestParseIntent(t *testing.T) {
	scenes := []string{"study", "chill", "sleep"}
	cases := []struct {
		text string
		want intent
	}{
		{"study mode", intent{Kind: "scene", Scene: "study"}},
		{"activate chill", intent{Kind: "scene", Scene: "chill"}},
		{"good night", intent{Kind: "scene", Scene: "sleep"}},
		{"turn on the light", intent{Kind: "power", On: true}},
		{"switch off the lamp", intent{Kind: "power", On: false}},
		{"set the light to fifty percent", intent{Kind: "brightness", Value: 50}},
		{"brightness twenty five", intent{Kind: "brightness", Value: 25}},
		{"lamp at one hundred", intent{Kind: "brightness", Value: 100}},
		{"make it a bit brighter", intent{Kind: "dim", Value: 20}},
		{"dim the lights", intent{Kind: "dim", Value: -20}},
		{"make the light red", intent{Kind: "color", Color: "red"}},
		{"warm white", intent{Kind: "white", Temp: 10}},
		{"add a to do buy milk", intent{Kind: "todo", Title: "buy milk"}},
		{"add todo call mum tomorrow", intent{Kind: "todo", Title: "call mum", Tomorrow: true}},
		{"remind me to water the plants", intent{Kind: "todo", Title: "water the plants"}},
		{"add a task to finish the report", intent{Kind: "todo", Title: "finish the report"}},
		{"mark buy milk as done", intent{Kind: "done", Title: "buy milk"}},
		{"i finished the report", intent{Kind: "done", Title: "the report"}},
		{"what's next", intent{Kind: "next"}},
		{"what do i have today", intent{Kind: "next"}},
		{"when is my next deadline", intent{Kind: "deadline"}},
		{"what time is it", intent{Kind: "time"}},
		{"read my to dos", intent{Kind: "todos"}},
	}
	for _, c := range cases {
		got, ok := parseIntent(c.text, scenes)
		got.LightWords = "" // not compared
		if !ok || got != c.want {
			t.Errorf("%q\n  got  %+v (ok=%v)\n  want %+v", c.text, got, ok, c.want)
		}
	}
	if _, ok := parseIntent("the weather is nice", scenes); ok {
		t.Error("should not understand random sentences")
	}
}

func TestBestMatch(t *testing.T) {
	todos := []todoRow{{1, "Buy milk"}, {2, "Finish the IDS report"}, {3, "Call mum"}}
	if b, sc := bestMatch("the report", todos); b.ID != 2 || sc < 0.5 {
		t.Errorf("report → %v %.2f", b, sc)
	}
	if b, sc := bestMatch("buy milk", todos); b.ID != 1 || sc != 1 {
		t.Errorf("milk → %v %.2f", b, sc)
	}
	if b, sc := bestMatch("finishing ids", todos); b.ID != 2 || sc < 0.5 {
		t.Errorf("finishing ids → %v %.2f", b, sc)
	}
	if _, sc := bestMatch("walk the dog", todos); sc >= 0.5 {
		t.Errorf("walk the dog should not match, got %.2f", sc)
	}
}
