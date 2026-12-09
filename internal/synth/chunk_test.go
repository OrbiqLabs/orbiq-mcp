package synth

import (
	"strings"
	"testing"
)

func TestChunkShortTextIsOneChunk(t *testing.T) {
	got := Chunk("  [excited] Hello there! How are you?  ")
	if len(got) != 1 || got[0] != "[excited] Hello there! How are you?" {
		t.Fatalf("got %q", got)
	}
}

func TestChunkSplitsLongTextAtSentences(t *testing.T) {
	s := strings.Repeat("This is a fairly ordinary sentence for testing. ", 12)
	got := Chunk(s)
	if len(got) < 2 {
		t.Fatalf("expected several chunks, got %d", len(got))
	}
	for _, c := range got {
		if textWeight(c) > chunkBudget {
			t.Errorf("chunk over budget (%.0f): %q", textWeight(c), c)
		}
		if !strings.HasSuffix(c, ".") {
			t.Errorf("chunk does not end at a sentence boundary: %q", c)
		}
	}
}

func TestChunkCarriesLeadingTag(t *testing.T) {
	s := "[whispers] " + strings.Repeat("Keep your voice down, they can hear us. ", 10)
	got := Chunk(s)
	if len(got) < 2 {
		t.Fatalf("expected several chunks, got %d", len(got))
	}
	for _, c := range got {
		if !strings.HasPrefix(c, "[whispers]") {
			t.Errorf("chunk lost the direction tag: %q", c)
		}
	}
}

func TestChunkCJK(t *testing.T) {
	s := strings.Repeat("那天晚上，整栋楼突然停电了。", 12)
	got := Chunk(s)
	if len(got) < 2 {
		t.Fatalf("expected CJK text to split, got %d chunk(s)", len(got))
	}
	for _, c := range got {
		if !strings.HasSuffix(c, "。") {
			t.Errorf("CJK chunk not at sentence end: %q", c)
		}
	}
}

func TestChunkHardCutsUnpunctuatedText(t *testing.T) {
	s := strings.Repeat("字", 400)
	got := Chunk(s)
	if len(got) < 3 {
		t.Fatalf("expected hard cuts, got %d", len(got))
	}
	if strings.Join(got, "") != s {
		t.Fatalf("hard cut lost text")
	}
}

func TestTagsDoNotCountTowardBudget(t *testing.T) {
	if w := textWeight("[very long direction tag that is not spoken]"); w != 0 {
		t.Fatalf("tag weight = %v", w)
	}
}

func TestHasCJK(t *testing.T) {
	cases := []struct {
		text string
		want bool
	}{
		{"你听，外面好像有脚步声。", true},
		{"やった！ついに完成したよ！", true},
		{"カタカナと漢字", true},
		{"안녕하세요, 반갑습니다.", true},
		{"Hello 世界", true},
		{"Ở bộ lạc Hố Băng có một luật siêu dị!", false},
		{"[warmly] Xin chào mọi người! Today is great.", false},
		{"¡No puedo creer que me hayas mentido otra vez!", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := HasCJK(tc.text); got != tc.want {
			t.Errorf("HasCJK(%q) = %v, want %v", tc.text, got, tc.want)
		}
	}
}
