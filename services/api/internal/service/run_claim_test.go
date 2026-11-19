package service

import "testing"

func TestDaemonVersionTooOld(t *testing.T) {
	cases := []struct {
		version, min string
		want         bool
	}{
		{"", "", false},
		{"dev", "", false},
		{"anything", "", false},
		{"", "20261119-120000-abc1234", true},
		{"dev", "20261119-120000-abc1234", true},
		{"20261118-090000-aaa", "20261119-120000-bbb", true},
		{"20261119-120000-bbb", "20261119-120000-bbb", false},
		{"20261120-080000-ccc", "20261119-120000-bbb", false},
		{" 20261119-120000-bbb ", " 20261119-120000-bbb ", false},
	}
	for _, tc := range cases {
		if got := daemonVersionTooOld(tc.version, tc.min); got != tc.want {
			t.Errorf("daemonVersionTooOld(%q, %q) = %v, want %v", tc.version, tc.min, got, tc.want)
		}
	}
}
