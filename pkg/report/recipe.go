// SPDX-FileCopyrightText: The RamenDR authors
// SPDX-License-Identifier: Apache-2.0

package report

import (
	"maps"
	"slices"
)

// GroupSummary is the summary of a group in a recipe.
type GroupSummary struct {
	Name           string          `json:"name"`
	Type           ValidatedString `json:"type"`
	BackupRef      ValidatedString `json:"backupRef"`
	SelectResource ValidatedString `json:"selectResource"`
}

// HookSummary is the summary of a hook in a recipe.
type HookSummary struct {
	Name           string          `json:"name"`
	Type           ValidatedString `json:"type"`
	Namespace      ValidatedString `json:"namespace"`
	SelectResource ValidatedString `json:"selectResource"`
	OnError        ValidatedString `json:"onError"`
}

// WorkflowSummary is the summary of a workflow in a recipe.
type WorkflowSummary struct {
	Name     string                       `json:"name"`
	Sequence []map[string]ValidatedString `json:"sequence"`
}

// RecipeSummary is the recipe validation status report.
type RecipeSummary struct {
	Name      string            `json:"name"`
	Namespace string            `json:"namespace"`
	Groups    []GroupSummary    `json:"groups"`
	Hooks     []HookSummary     `json:"hooks"`
	Workflows []WorkflowSummary `json:"workflows"`
}

// Equal returns true if workflow summary is equal to other workflow summary.
func (w *WorkflowSummary) Equal(o *WorkflowSummary) bool {
	if w == o {
		return true
	}
	if o == nil {
		return false
	}
	if w.Name != o.Name {
		return false
	}

	return slices.EqualFunc(w.Sequence, o.Sequence, maps.Equal)
}

// Equal returns true if recipe report is equal to other recipe report.
func (r *RecipeSummary) Equal(o *RecipeSummary) bool {
	if r == o {
		return true
	}
	if o == nil {
		return false
	}
	if r.Name != o.Name {
		return false
	}

	if r.Namespace != o.Namespace {
		return false
	}
	if !slices.Equal(r.Groups, o.Groups) {
		return false
	}
	if !slices.Equal(r.Hooks, o.Hooks) {
		return false
	}
	return slices.EqualFunc(r.Workflows, o.Workflows, func(a, b WorkflowSummary) bool {
		return a.Equal(&b)
	})
}
