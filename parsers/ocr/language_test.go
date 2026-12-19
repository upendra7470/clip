package ocr

import "testing"

func TestExternalLanguage(t *testing.T) {
	for input, want := range map[string]string{"te": "tel", "eng+tel": "eng+tel", "hi": "hin", "auto": "", "en": "", "../tel": "", "--help": ""} {
		if got := ExternalLanguage(input); got != want {
			t.Errorf("language %q = %q, want %q", input, got, want)
		}
	}
}
