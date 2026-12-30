package commerce

import "testing"

func TestNormalizeDeliveryCountryPrefersExplicitChoiceAndFailsClosed(t *testing.T) {
	tests := []struct {
		name, requested, inferred, want string
		wantErr                         bool
	}{
		{name: "default", want: "IN"},
		{name: "inferred us", inferred: "us", want: "US"},
		{name: "explicit overrides inferred", requested: "IN", inferred: "US", want: "IN"},
		{name: "unsupported explicit", requested: "CA", wantErr: true},
		{name: "unsupported inferred", inferred: "GB", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NormalizeDeliveryCountry(tc.requested, tc.inferred)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected unsupported-country error, got %q", got)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("country=%q err=%v, want %q", got, err, tc.want)
			}
		})
	}
}
