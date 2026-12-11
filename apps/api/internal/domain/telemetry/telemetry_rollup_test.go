package telemetry

import "testing"

func TestChooseRollupTier(t *testing.T) {
	hour := int64(60 * 60 * 1000)

	cases := []struct {
		want string
		span int64
	}{
		{span: hour, want: "1m"},
		{span: 7 * hour, want: "15m"},
		{span: 8 * 24 * hour, want: "1h"},
		{span: 40 * 24 * hour, want: "1d"},
	}

	for _, c := range cases {
		if got := ChooseRollupTier(0, c.span); got != c.want {
			t.Errorf("span %d: got %q, want %q", c.span, got, c.want)
		}
	}
}
