package blocks

import "testing"

func TestNormalize(t *testing.T) {
	if got, err := Normalize(""); err != nil || got != "[]" {
		t.Fatalf("empty: %q %v", got, err)
	}
	if _, err := Normalize(`[{"id":"a","type":"slider","items":[{"image":"https://s3.example.com/a.jpg"}]}]`); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		`{}`, `[{"type":"script"}]`, `[{"type":"cta","button_url":"javascript:alert(1)"}]`,
		`[{"type":"text","html":"<b>"}]`, `[] []`,
	} {
		if _, err := Normalize(bad); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

func TestNormalizeBackground(t *testing.T) {
	if _, err := NormalizeBackground(`{"type":"gradient","color":"#000000","color2":"#ffffff","angle":135}`); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{`{"type":"color","color":"red;x:y"}`, `{"type":"image","image":"/a) url(x"}`, `{"type":"video"}`} {
		if _, err := NormalizeBackground(bad); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}
