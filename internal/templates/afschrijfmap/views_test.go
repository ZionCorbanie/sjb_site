package afschrijfmap

import "testing"

func TestHourFreeRangePrefersFullHourAndFallsBackToFreeHalfHour(t *testing.T) {
	block := func(start, end int) ScheduleBlockView {
		return ScheduleBlockView{StartSlot: start, EndSlot: end}
	}
	cases := []struct {
		name       string
		blocks     []ScheduleBlockView
		hour       int
		wantStart  int
		wantEnd    int
		wantExists bool
	}{
		{name: "fully free hour", hour: 0, wantStart: 0, wantEnd: 2, wantExists: true},
		{name: "first half occupied", blocks: []ScheduleBlockView{block(0, 1)}, hour: 0, wantStart: 1, wantEnd: 2, wantExists: true},
		{name: "second half occupied", blocks: []ScheduleBlockView{block(1, 2)}, hour: 0, wantStart: 0, wantEnd: 1, wantExists: true},
		{name: "fully occupied hour", blocks: []ScheduleBlockView{block(0, 2)}, hour: 0},
		{name: "later hour", blocks: []ScheduleBlockView{block(0, 2), block(2, 3)}, hour: 5, wantStart: 10, wantEnd: 12, wantExists: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			start, end, ok := HourFreeRange(tc.blocks, tc.hour)
			if start != tc.wantStart || end != tc.wantEnd || ok != tc.wantExists {
				t.Fatalf("HourFreeRange(%d) = (%d, %d, %v), want (%d, %d, %v)", tc.hour, start, end, ok, tc.wantStart, tc.wantEnd, tc.wantExists)
			}
		})
	}
}
