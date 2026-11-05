package service

import (
	"testing"
	"time"
)

func TestNextCronTime(t *testing.T) {
	shanghai, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	newYork, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		expr string
		loc  *time.Location
		from time.Time
		want time.Time
	}{
		{
			name: "every five minutes",
			expr: "*/5 * * * *",
			loc:  time.UTC,
			from: time.Date(2026, 1, 1, 12, 1, 0, 0, time.UTC),
			want: time.Date(2026, 1, 1, 12, 5, 0, 0, time.UTC),
		},
		{
			name: "weekday at nine in Shanghai",
			expr: "0 9 * * 1-5",
			loc:  shanghai,
			from: time.Date(2026, 1, 2, 23, 0, 0, 0, shanghai), // Friday 23:00
			want: time.Date(2026, 1, 5, 9, 0, 0, 0, shanghai),  // Monday 09:00
		},
		{
			name: "list and range",
			expr: "0,30 9-10 * * *",
			loc:  time.UTC,
			from: time.Date(2026, 1, 1, 9, 29, 0, 0, time.UTC),
			want: time.Date(2026, 1, 1, 9, 30, 0, 0, time.UTC),
		},
		{
			name: "dom or dow",
			expr: "0 0 1 * 1",
			loc:  time.UTC,
			from: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC),
			want: time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC), // next Monday
		},
		{
			name: "dst spring forward skips missing hour",
			expr: "30 2 * * *",
			loc:  newYork,
			from: time.Date(2026, 3, 8, 0, 0, 0, 0, newYork),
			want: time.Date(2026, 3, 9, 2, 30, 0, 0, newYork),
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			spec, err := parseCron(test.expr)
			if err != nil {
				t.Fatal(err)
			}
			got, err := nextCronTime(spec, test.loc, test.from)
			if err != nil {
				t.Fatal(err)
			}
			if !got.Equal(test.want) {
				t.Fatalf("next = %s, want %s", got, test.want)
			}
		})
	}
}

func TestParseCronRejectsInvalidExpressions(t *testing.T) {
	for _, expr := range []string{
		"", "* * * *", "60 * * * *", "* 24 * * *", "*/0 * * * *",
		"5-1 * * * *", "a * * * *",
	} {
		if _, err := parseCron(expr); err == nil {
			t.Fatalf("expected %q to fail", expr)
		}
	}
}
