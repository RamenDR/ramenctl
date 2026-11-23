// SPDX-FileCopyrightText: The RamenDR authors
// SPDX-License-Identifier: Apache-2.0

package report_test

import (
	"slices"
	"testing"

	"sigs.k8s.io/yaml"

	"github.com/ramendr/ramenctl/pkg/helpers"
	"github.com/ramendr/ramenctl/pkg/report"
)

func TestWorkflowSummaryEqual(t *testing.T) {
	w1 := testWorkflowSummary()
	t.Run("equal to self", func(t *testing.T) {
		w2 := w1
		if !w1.Equal(w2) {
			t.Error("workflow summary not equal to self")
		}
	})
	t.Run("not equal to nil", func(t *testing.T) {
		if w1.Equal(nil) {
			t.Error("workflow summary equal to nil")
		}
	})
	t.Run("different keys with same non-empty value", func(t *testing.T) {
		a := report.WorkflowSummary{
			Sequence: []map[string]report.ValidatedString{
				{"group": {Value: "data"}},
			},
		}
		b := report.WorkflowSummary{
			Sequence: []map[string]report.ValidatedString{
				{"hook": {Value: "data"}},
			},
		}

		if a.Equal(&b) {
			t.Error("workflows with different entry keys compared equal")
		}
	})
	t.Run("different keys with empty values", func(t *testing.T) {
		a := report.WorkflowSummary{
			Sequence: []map[string]report.ValidatedString{
				{"group": {}},
			},
		}
		b := report.WorkflowSummary{
			Sequence: []map[string]report.ValidatedString{
				{"hook": {}},
			},
		}

		if a.Equal(&b) {
			t.Error("workflows with different entry keys compared equal")
		}
	})

	cases := []struct {
		name   string
		modify func(w *report.WorkflowSummary)
		equal  bool
	}{
		{"equal values", func(*report.WorkflowSummary) {}, true},
		{"name", func(w *report.WorkflowSummary) {
			w.Name = helpers.Modified
		}, false},
		{"sequence length", func(w *report.WorkflowSummary) {
			w.Sequence = append(w.Sequence, map[string]report.ValidatedString{
				"hook": {Value: "cleanup"},
			})
		}, false},
		{"sequence order", func(w *report.WorkflowSummary) {
			slices.Reverse(w.Sequence)
		}, false},
		{"sequence entry value", func(w *report.WorkflowSummary) {
			w.Sequence[0]["group"] = report.ValidatedString{Value: helpers.Modified}
		}, false},
		{"sequence entry key", func(w *report.WorkflowSummary) {
			w.Sequence[0] = map[string]report.ValidatedString{
				"hook": {Value: "data"},
			}
		}, false},
		{"sequence entry extra key", func(w *report.WorkflowSummary) {
			w.Sequence[0]["hook"] = report.ValidatedString{Value: "check"}
		}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w2 := testWorkflowSummary()
			tc.modify(w2)
			if got := w1.Equal(w2); got != tc.equal {
				t.Errorf("w1.Equal(w2) = %v, want %v", got, tc.equal)
			}
			if got := w2.Equal(w1); got != tc.equal {
				t.Errorf("w2.Equal(w1) = %v, want %v", got, tc.equal)
			}
		})
	}
}

func TestRecipeSummaryEqual(t *testing.T) {
	r1 := testRecipeSummary()
	t.Run("equal to self", func(t *testing.T) {
		r2 := r1
		if !r1.Equal(r2) {
			t.Error("recipe summary not equal to self")
		}
	})
	t.Run("not equal to nil", func(t *testing.T) {
		if r1.Equal(nil) {
			t.Error("recipe summary equal to nil")
		}
	})

	cases := []struct {
		name   string
		modify func(r *report.RecipeSummary)
		equal  bool
	}{
		{"equal values", func(*report.RecipeSummary) {}, true},
		{"name", func(r *report.RecipeSummary) {
			r.Name = helpers.Modified
		}, false},
		{"namespace", func(r *report.RecipeSummary) {
			r.Namespace = helpers.Modified
		}, false},
		{"group", func(r *report.RecipeSummary) {
			r.Groups[0].Name = helpers.Modified
		}, false},
		{"hook", func(r *report.RecipeSummary) {
			r.Hooks[0].OnError.Value = helpers.Modified
		}, false},
		{"workflow", func(r *report.RecipeSummary) {
			r.Workflows[0].Sequence[0]["group"] = report.ValidatedString{Value: helpers.Modified}
		}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r2 := testRecipeSummary()
			tc.modify(r2)
			if got := r1.Equal(r2); got != tc.equal {
				t.Errorf("r1.Equal(r2) = %v, want %v", got, tc.equal)
			}
			if got := r2.Equal(r1); got != tc.equal {
				t.Errorf("r2.Equal(r1) = %v, want %v", got, tc.equal)
			}
		})
	}
}

func TestRecipeSummaryMarshaling(t *testing.T) {
	r1 := testRecipeSummary()
	data, err := yaml.Marshal(r1)
	if err != nil {
		t.Fatal(err)
	}
	r2 := &report.RecipeSummary{}
	if err := yaml.Unmarshal(data, r2); err != nil {
		t.Fatal(err)
	}
	if !r1.Equal(r2) {
		t.Fatalf("recipe summaries are not equal\n%s", helpers.UnifiedDiff(t, r1, r2))
	}
}

func testGroupSummary() *report.GroupSummary {
	return &report.GroupSummary{
		Name:           "data",
		Type:           report.ValidatedString{Value: "volume"},
		BackupRef:      report.ValidatedString{Value: "backup"},
		SelectResource: report.ValidatedString{Value: "pvc"},
	}
}

func testHookSummary() *report.HookSummary {
	return &report.HookSummary{
		Name:           "check",
		Type:           report.ValidatedString{Value: "exec"},
		Namespace:      report.ValidatedString{Value: "app"},
		SelectResource: report.ValidatedString{Value: "deployment"},
		OnError:        report.ValidatedString{Value: "fail"},
	}
}

func testWorkflowSummary() *report.WorkflowSummary {
	return &report.WorkflowSummary{
		Name: "backup",
		Sequence: []map[string]report.ValidatedString{
			{"group": {Value: "data"}},
			{"hook": {Value: "check"}},
		},
	}
}

func testRecipeSummary() *report.RecipeSummary {
	return &report.RecipeSummary{
		Name:      "recipe",
		Namespace: "app",
		Groups:    []report.GroupSummary{*testGroupSummary()},
		Hooks:     []report.HookSummary{*testHookSummary()},
		Workflows: []report.WorkflowSummary{*testWorkflowSummary()},
	}
}
