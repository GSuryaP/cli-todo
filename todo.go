package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/aquasecurity/table"
)

// Priority represents the importance level of a Todo item.
type Priority string

const (
	PriorityLow    Priority = "low"
	PriorityMedium Priority = "medium"
	PriorityHigh   Priority = "high"
)

// ParsePriority parses a priority string (full name or l/m/h shorthand).
func ParsePriority(s string) (Priority, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "m", "med", "medium":
		return PriorityMedium, nil
	case "l", "low":
		return PriorityLow, nil
	case "h", "high":
		return PriorityHigh, nil
	default:
		return "", fmt.Errorf("invalid priority %q: use low, medium, or high", s)
	}
}

func (p Priority) rank() int {
	switch p {
	case PriorityHigh:
		return 3
	case PriorityMedium, "":
		return 2
	case PriorityLow:
		return 1
	default:
		return 0
	}
}

func (p Priority) badge() string {
	switch p {
	case PriorityHigh:
		return "🔴 high"
	case PriorityLow:
		return "🟢 low"
	case PriorityMedium, "":
		return "🟡 medium"
	default:
		return string(p)
	}
}

// ParseDueDate parses a due date string into a local time.Time.
// Supported formats: YYYY-MM-DD, YYYY-MM-DD HH:MM, RFC3339, "today", "tomorrow", "+Nd".
func ParseDueDate(s string, now time.Time) (*time.Time, error) {
	raw := strings.ToLower(strings.TrimSpace(s))
	if raw == "" {
		return nil, nil
	}

	loc := now.Location()
	endOfDay := func(t time.Time) time.Time {
		return time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 0, 0, loc)
	}

	switch raw {
	case "today":
		t := endOfDay(now)
		return &t, nil
	case "tomorrow":
		t := endOfDay(now.AddDate(0, 0, 1))
		return &t, nil
	}

	if strings.HasPrefix(raw, "+") && strings.HasSuffix(raw, "d") {
		daysStr := strings.TrimSuffix(strings.TrimPrefix(raw, "+"), "d")
		days, err := strconv.Atoi(daysStr)
		if err != nil || days < 0 {
			return nil, fmt.Errorf("invalid relative due date %q: use +Nd (e.g. +3d)", s)
		}
		t := endOfDay(now.AddDate(0, 0, days))
		return &t, nil
	}

	if t, err := time.ParseInLocation("2006-01-02 15:04", strings.TrimSpace(s), loc); err == nil {
		return &t, nil
	}
	if t, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(s), loc); err == nil {
		eod := endOfDay(t)
		return &eod, nil
	}
	if t, err := time.Parse(time.RFC3339, strings.TrimSpace(s)); err == nil {
		return &t, nil
	}

	return nil, fmt.Errorf("invalid due date %q: use YYYY-MM-DD, YYYY-MM-DD HH:MM, today, tomorrow, or +Nd", s)
}

// NormalizeTags splits a comma-separated tag string into trimmed, deduplicated lowercase tags.
func NormalizeTags(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	seen := make(map[string]struct{})
	var tags []string
	for _, part := range strings.Split(raw, ",") {
		tag := strings.ToLower(strings.TrimSpace(part))
		if tag == "" {
			continue
		}
		if _, ok := seen[tag]; !ok {
			seen[tag] = struct{}{}
			tags = append(tags, tag)
		}
	}
	return tags
}

// Todo represents a single task item.
type Todo struct {
	Title       string     `json:"Title"`
	Completed   bool       `json:"Completed"`
	Priority    Priority   `json:"Priority,omitempty"`
	Tags        []string   `json:"Tags,omitempty"`
	DueAt       *time.Time `json:"DueAt,omitempty"`
	CreatedAt   time.Time  `json:"CreatedAt"`
	CompletedAt *time.Time `json:"CompletedAt,omitempty"`
}

// Todos is a collection of Todo items.
type Todos []Todo

// ListOptions controls filtering and sorting when displaying todos.
type ListOptions struct {
	Filter   string // all, pending, done
	Priority string // "", low, medium, high
	Tag      string
	Search   string
	SortBy   string // index, priority, due, created, status
}

type indexedTodo struct {
	Index int
	Todo  Todo
}

func (todos *Todos) add(title string, priority Priority, tags []string, dueAt *time.Time) error {
	cleanTitle := strings.TrimSpace(title)
	if cleanTitle == "" {
		return errors.New("title cannot be empty")
	}
	if priority == "" {
		priority = PriorityMedium
	}

	todo := Todo{
		Title:     cleanTitle,
		Completed: false,
		Priority:  priority,
		Tags:      tags,
		DueAt:     dueAt,
		CreatedAt: time.Now(),
	}

	*todos = append(*todos, todo)
	return nil
}

func (todos *Todos) validateIndex(index int) error {
	if len(*todos) == 0 {
		return errors.New("todo list is empty")
	}
	if index < 0 || index >= len(*todos) {
		return fmt.Errorf("invalid index %d: must be between 0 and %d", index, len(*todos)-1)
	}
	return nil
}

func (todos *Todos) delete(index int) (Todo, error) {
	t := *todos
	if err := t.validateIndex(index); err != nil {
		return Todo{}, err
	}

	removed := t[index]
	*todos = append(t[:index], t[index+1:]...)
	return removed, nil
}

func (todos *Todos) toggle(index int) (Todo, error) {
	t := *todos
	if err := t.validateIndex(index); err != nil {
		return Todo{}, err
	}

	if !t[index].Completed {
		now := time.Now()
		t[index].CompletedAt = &now
		t[index].Completed = true
	} else {
		t[index].CompletedAt = nil
		t[index].Completed = false
	}

	return t[index], nil
}

func (todos *Todos) edit(index int, title string, priority *Priority, tags []string, updateTags bool, dueAt *time.Time, clearDue bool) error {
	t := *todos
	if err := t.validateIndex(index); err != nil {
		return err
	}

	if title != "" {
		cleanTitle := strings.TrimSpace(title)
		if cleanTitle == "" {
			return errors.New("title cannot be empty")
		}
		t[index].Title = cleanTitle
	}
	if priority != nil {
		t[index].Priority = *priority
	}
	if updateTags {
		t[index].Tags = tags
	}
	if clearDue {
		t[index].DueAt = nil
	} else if dueAt != nil {
		t[index].DueAt = dueAt
	}

	return nil
}

func (todos *Todos) clearCompleted() int {
	kept := make(Todos, 0, len(*todos))
	removed := 0
	for _, t := range *todos {
		if t.Completed {
			removed++
			continue
		}
		kept = append(kept, t)
	}
	*todos = kept
	return removed
}

func (todos *Todos) filterAndSort(opts ListOptions) ([]indexedTodo, error) {
	filter := strings.ToLower(strings.TrimSpace(opts.Filter))
	if filter == "" {
		filter = "all"
	}
	if filter != "all" && filter != "pending" && filter != "done" {
		return nil, fmt.Errorf("invalid filter %q: use all, pending, or done", opts.Filter)
	}

	var priorityFilter Priority
	if strings.TrimSpace(opts.Priority) != "" {
		p, err := ParsePriority(opts.Priority)
		if err != nil {
			return nil, err
		}
		priorityFilter = p
	}

	tagFilter := strings.ToLower(strings.TrimSpace(opts.Tag))
	searchFilter := strings.ToLower(strings.TrimSpace(opts.Search))

	var result []indexedTodo
	for i, t := range *todos {
		if filter == "pending" && t.Completed {
			continue
		}
		if filter == "done" && !t.Completed {
			continue
		}
		if priorityFilter != "" {
			tp := t.Priority
			if tp == "" {
				tp = PriorityMedium
			}
			if tp != priorityFilter {
				continue
			}
		}
		if tagFilter != "" && !hasTag(t.Tags, tagFilter) {
			continue
		}
		if searchFilter != "" && !matchesSearch(t, searchFilter) {
			continue
		}
		result = append(result, indexedTodo{Index: i, Todo: t})
	}

	sortBy := strings.ToLower(strings.TrimSpace(opts.SortBy))
	if sortBy == "" {
		sortBy = "index"
	}

	switch sortBy {
	case "index":
		// already in index order
	case "priority":
		sort.SliceStable(result, func(i, j int) bool {
			return result[i].Todo.Priority.rank() > result[j].Todo.Priority.rank()
		})
	case "due":
		sort.SliceStable(result, func(i, j int) bool {
			di, dj := result[i].Todo.DueAt, result[j].Todo.DueAt
			if di == nil && dj == nil {
				return result[i].Index < result[j].Index
			}
			if di == nil {
				return false
			}
			if dj == nil {
				return true
			}
			return di.Before(*dj)
		})
	case "created":
		sort.SliceStable(result, func(i, j int) bool {
			return result[i].Todo.CreatedAt.After(result[j].Todo.CreatedAt)
		})
	case "status":
		sort.SliceStable(result, func(i, j int) bool {
			if result[i].Todo.Completed == result[j].Todo.Completed {
				return result[i].Index < result[j].Index
			}
			return !result[i].Todo.Completed && result[j].Todo.Completed
		})
	default:
		return nil, fmt.Errorf("invalid sort %q: use index, priority, due, created, or status", opts.SortBy)
	}

	return result, nil
}

func hasTag(tags []string, target string) bool {
	for _, tag := range tags {
		if strings.ToLower(tag) == target {
			return true
		}
	}
	return false
}

func matchesSearch(t Todo, query string) bool {
	if strings.Contains(strings.ToLower(t.Title), query) {
		return true
	}
	for _, tag := range t.Tags {
		if strings.Contains(strings.ToLower(tag), query) {
			return true
		}
	}
	return false
}

func (todos *Todos) print() {
	_ = todos.printTo(os.Stdout, ListOptions{})
}

func (todos *Todos) printTo(w io.Writer, opts ListOptions) error {
	items, err := todos.filterAndSort(opts)
	if err != nil {
		return err
	}

	if len(*todos) == 0 {
		fmt.Fprintln(w, "No todos yet. Add one with: -add \"Your task\"")
		return nil
	}

	if len(items) == 0 {
		fmt.Fprintln(w, "No todos match the current filter.")
		return nil
	}

	tbl := table.New(w)
	tbl.SetRowLines(false)
	tbl.SetHeaders("#", "Status", "Priority", "Title", "Tags", "Due", "Created", "Completed At")

	now := time.Now()
	const timeFmt = "2006-01-02 15:04"

	for _, item := range items {
		t := item.Todo
		status := "⏳ Pending"
		completedAt := "-"
		if t.Completed {
			status = "✅ Done"
			if t.CompletedAt != nil {
				completedAt = t.CompletedAt.Format(timeFmt)
			}
		}

		tags := "-"
		if len(t.Tags) > 0 {
			tags = strings.Join(t.Tags, ", ")
		}

		due := "-"
		if t.DueAt != nil {
			due = t.DueAt.Format(timeFmt)
			if !t.Completed && t.DueAt.Before(now) {
				due = "⚠️ " + due
			}
		}

		tbl.AddRow(
			strconv.Itoa(item.Index),
			status,
			t.Priority.badge(),
			t.Title,
			tags,
			due,
			t.CreatedAt.Format(timeFmt),
			completedAt,
		)
	}
	tbl.Render()

	pendingCount := 0
	doneCount := 0
	for _, t := range *todos {
		if t.Completed {
			doneCount++
		} else {
			pendingCount++
		}
	}
	fmt.Fprintf(w, "Showing %d of %d todos (%d pending, %d done)\n", len(items), len(*todos), pendingCount, doneCount)
	return nil
}
