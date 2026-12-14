package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTodoAddEditToggleDeleteClear(t *testing.T) {
	var todos Todos

	if err := todos.add("   ", PriorityMedium, nil, nil); err == nil {
		t.Fatal("expected error for empty title")
	}

	if err := todos.add("Buy milk", PriorityHigh, []string{"errands"}, nil); err != nil {
		t.Fatalf("unexpected error adding todo: %v", err)
	}
	if len(todos) != 1 || todos[0].Title != "Buy milk" || todos[0].Priority != PriorityHigh {
		t.Fatalf("unexpected todo state after add: %+v", todos)
	}

	// Toggle to completed
	updated, err := todos.toggle(0)
	if err != nil {
		t.Fatalf("unexpected error toggling: %v", err)
	}
	if !updated.Completed || updated.CompletedAt == nil {
		t.Fatalf("expected Completed=true and CompletedAt set, got %+v", updated)
	}

	// Toggle back to pending - must clear CompletedAt
	updated, err = todos.toggle(0)
	if err != nil {
		t.Fatalf("unexpected error untoggling: %v", err)
	}
	if updated.Completed || updated.CompletedAt != nil {
		t.Fatalf("expected Completed=false and CompletedAt=nil, got %+v", updated)
	}

	// Edit title and priority
	newPrio := PriorityLow
	if err := todos.edit(0, "Buy oat milk", &newPrio, []string{"groceries"}, true, nil, false); err != nil {
		t.Fatalf("unexpected error editing: %v", err)
	}
	if todos[0].Title != "Buy oat milk" || todos[0].Priority != PriorityLow || len(todos[0].Tags) != 1 || todos[0].Tags[0] != "groceries" {
		t.Fatalf("unexpected todo after edit: %+v", todos[0])
	}

	// Add a second todo, complete first, and clearCompleted
	if err := todos.add("Read book", PriorityMedium, nil, nil); err != nil {
		t.Fatalf("unexpected error adding second todo: %v", err)
	}
	if _, err := todos.toggle(0); err != nil {
		t.Fatalf("unexpected error toggling: %v", err)
	}
	if removed := todos.clearCompleted(); removed != 1 {
		t.Fatalf("expected 1 cleared todo, got %d", removed)
	}
	if len(todos) != 1 || todos[0].Title != "Read book" {
		t.Fatalf("unexpected remaining todos after clearCompleted: %+v", todos)
	}

	// Delete remaining
	if _, err := todos.delete(0); err != nil {
		t.Fatalf("unexpected error deleting: %v", err)
	}
	if len(todos) != 0 {
		t.Fatalf("expected empty todos after delete, got %d", len(todos))
	}
}

func TestParseDueDateAndPriority(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.Local)

	for _, tc := range []struct {
		in   string
		want time.Time
	}{
		{"today", time.Date(2026, 12, 14, 23, 59, 0, 0, time.Local)},
		{"tomorrow", time.Date(2026, 12, 15, 23, 59, 0, 0, time.Local)},
		{"+3d", time.Date(2026, 12, 17, 23, 59, 0, 0, time.Local)},
		{"2026-12-20", time.Date(2026, 12, 20, 23, 59, 0, 0, time.Local)},
		{"2026-12-20 14:30", time.Date(2026, 12, 20, 14, 30, 0, 0, time.Local)},
	} {
		got, err := ParseDueDate(tc.in, now)
		if err != nil {
			t.Fatalf("ParseDueDate(%q) error: %v", tc.in, err)
		}
		if got == nil || !got.Equal(tc.want) {
			t.Fatalf("ParseDueDate(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}

	if _, err := ParseDueDate("not-a-date", now); err == nil {
		t.Fatal("expected error for invalid due date")
	}

	if p, err := ParsePriority("H"); err != nil || p != PriorityHigh {
		t.Fatalf("ParsePriority(H) = %q, %v", p, err)
	}
	if _, err := ParsePriority("urgent"); err == nil {
		t.Fatal("expected error for invalid priority")
	}
}

func TestFilterAndSortPreservesIndices(t *testing.T) {
	todos := Todos{
		{Title: "Low task", Priority: PriorityLow, Tags: []string{"home"}, CreatedAt: time.Now()},
		{Title: "High task", Priority: PriorityHigh, Tags: []string{"work"}, CreatedAt: time.Now()},
		{Title: "Done task", Priority: PriorityMedium, Completed: true, Tags: []string{"work"}, CreatedAt: time.Now()},
	}

	items, err := todos.filterAndSort(ListOptions{Filter: "pending", SortBy: "priority"})
	if err != nil {
		t.Fatalf("unexpected filterAndSort error: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 pending items, got %d", len(items))
	}
	if items[0].Index != 1 || items[1].Index != 0 {
		t.Fatalf("expected original indices [1, 0], got [%d, %d]", items[0].Index, items[1].Index)
	}
}

func TestStorageLoadAndSave(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "todos.json")
	store := NewStorage[Todos](path)

	// Missing file should not error
	var loaded Todos
	if err := store.Load(&loaded); err != nil {
		t.Fatalf("expected nil error for missing file, got %v", err)
	}

	// Empty file should not error
	if err := os.WriteFile(path, []byte("   \n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := store.Load(&loaded); err != nil {
		t.Fatalf("expected nil error for empty file, got %v", err)
	}

	// Corrupted JSON should return error
	if err := os.WriteFile(path, []byte("{bad json"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := store.Load(&loaded); err == nil {
		t.Fatal("expected error for invalid JSON")
	}

	// Save and Load round-trip
	loaded = Todos{{Title: "Persisted", Priority: PriorityHigh, CreatedAt: time.Now().Truncate(time.Second)}}
	if err := store.Save(loaded); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	var roundTrip Todos
	if err := store.Load(&roundTrip); err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if len(roundTrip) != 1 || roundTrip[0].Title != "Persisted" || roundTrip[0].Priority != PriorityHigh {
		t.Fatalf("round-trip mismatch: %+v", roundTrip)
	}
}

func TestCmdFlagsExecute(t *testing.T) {
	var todos Todos
	var out bytes.Buffer

	cf, err := ParseCmdFlags([]string{"-add", "Write tests", "-priority", "high", "-tags", "go,cli", "-due", "tomorrow"}, &out)
	if err != nil {
		t.Fatalf("ParseCmdFlags failed: %v", err)
	}
	mutated, err := cf.Execute(&todos, &out)
	if err != nil || !mutated {
		t.Fatalf("Execute add failed: mutated=%v err=%v", mutated, err)
	}

	// Edit metadata without changing title, and clear due date
	out.Reset()
	cf, err = ParseCmdFlags([]string{"-edit", "0", "-due", "none", "-priority", "low"}, &out)
	if err != nil {
		t.Fatalf("ParseCmdFlags edit failed: %v", err)
	}
	mutated, err = cf.Execute(&todos, &out)
	if err != nil || !mutated {
		t.Fatalf("Execute edit failed: mutated=%v err=%v", mutated, err)
	}
	if todos[0].DueAt != nil || todos[0].Priority != PriorityLow || todos[0].Title != "Write tests" {
		t.Fatalf("unexpected todo state after metadata edit: %+v", todos[0])
	}

	// List should not mutate
	out.Reset()
	cf, err = ParseCmdFlags([]string{"-list", "-search", "tests"}, &out)
	if err != nil {
		t.Fatalf("ParseCmdFlags list failed: %v", err)
	}
	mutated, err = cf.Execute(&todos, &out)
	if err != nil || mutated {
		t.Fatalf("Execute list unexpected: mutated=%v err=%v", mutated, err)
	}
	if !strings.Contains(out.String(), "Write tests") || !strings.Contains(out.String(), "Showing 1 of 1 todos") {
		t.Fatalf("unexpected list output:\n%s", out.String())
	}
}

