package preprocess

import "testing"

func TestDirectiveKeepsOrder(t *testing.T) {
	pre, err := Preprocess(`%%{init: {"z": 1, "b": {"y": [1, "x"], "a": null}, "m": true, "a": 1e3, "k": 2, "c": 3}}%%`+"\npie", nil)
	if err != nil {
		t.Fatal(err)
	}
	keys := ""
	for _, e := range pre.Config.Entries() {
		keys += e.Key
	}
	if keys != "zbmakc" || pre.Text != "pie" {
		t.Errorf("keys %q, text %q", keys, pre.Text)
	}
	if v, _ := pre.Config.Get("a"); v != 1000.0 {
		t.Errorf("a = %v", v)
	}
}

func TestCommentLines(t *testing.T) {
	for src, want := range map[string]string{
		"pie\n\n  \n %% gone\n\"a\": 1": "pie\n\"a\": 1",
		"pie\n%%\n\"a\": 1":             "pie\n%%\n\"a\": 1",
		"pie\n%%{keep\n%% à\nx":         "pie\n%%{keep\nx",
		"%% one\n%% two":                "",
		"pie %% stays":                  "pie %% stays",
	} {
		if got := CleanupComments(src, nil); got != want {
			t.Errorf("CleanupComments(%q) = %q, want %q", src, got, want)
		}
	}
}
