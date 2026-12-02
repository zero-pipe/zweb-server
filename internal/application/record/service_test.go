package record

import "testing"

func TestParseSlotLocator(t *testing.T) {
	cases := []struct {
		in   string
		want int64
	}{
		{"slot:42", 42},
		{"slot: 7 ", 7},
		{"  slot:123  ", 123},
		{"slot:0", 0},
		{"slot:-3", 0},
		{"slot:abc", 0},
		{"slot:", 0},
		{"", 0},
		{"/abs/path/mp4/1.mp4", 0},
		{"/abs/dir/fmp4", 0},
	}
	for _, c := range cases {
		if got := parseSlotLocator(c.in); got != c.want {
			t.Errorf("parseSlotLocator(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestSplitChannelKey(t *testing.T) {
	dev, ch := splitChannelKey("D0001_0001")
	if dev != "D0001" || ch != "0001" {
		t.Fatalf("splitChannelKey = (%q,%q), want (D0001,0001)", dev, ch)
	}
}
