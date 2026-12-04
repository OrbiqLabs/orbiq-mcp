package synth

import (
	"slices"
	"testing"
)

func TestVoiceOrder(t *testing.T) {
	id := func(s string) string { return s }
	cases := []struct {
		in   []string
		warm string
		want []string
	}{
		{[]string{"a", "b", "a", "b"}, "", []string{"a", "b"}},
		{[]string{"a", "b", "a", "c"}, "c", []string{"c", "a", "b"}},
		{[]string{"a", "b", "c"}, "b", []string{"b", "a", "c"}},
		{[]string{"a"}, "a", []string{"a"}},
		{[]string{"a", "b"}, "z", []string{"a", "b"}},
	}
	for _, c := range cases {
		if got := voiceOrder(c.in, id, c.warm); !slices.Equal(got, c.want) {
			t.Errorf("voiceOrder(%v, %q) = %v, want %v", c.in, c.warm, got, c.want)
		}
	}
}
