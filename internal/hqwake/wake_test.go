package hqwake

import "testing"

func TestPHQ006_ProactiveWakeClassesPriorityAndGrade(t *testing.T) {
	cases := []struct {
		class    string
		priority int
		grade    Grade
	}{
		{ClassStuckWorking, PriorityOutcome, GradeAttention},
		{ClassMatterNeglect, PriorityStanding, GradeAttention},
		{ClassHorizonBrief, PriorityStanding, GradeLedger},
	}
	for _, tc := range cases {
		line := Line(tc.class, "test", "detail")
		if got := ClassOf(line); got != tc.class {
			t.Errorf("ClassOf(%q) = %q, want %q", line, got, tc.class)
		}
		if got := PriorityOf(line); got != tc.priority {
			t.Errorf("PriorityOf(%q) = %d, want %d", tc.class, got, tc.priority)
		}
		if got := GradeOf(tc.class); got != tc.grade {
			t.Errorf("GradeOf(%q) = %v, want %v", tc.class, got, tc.grade)
		}
	}
}
