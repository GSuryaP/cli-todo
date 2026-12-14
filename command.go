package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
)

const defaultTodoFile = "todos.json"

// CmdFlags holds parsed CLI flags for the todo application.
type CmdFlags struct {
	Add      string
	Del      int
	Edit     string
	Toggle   int
	List     bool
	Clear    bool
	Priority string
	Tags     string
	Due      string
	Filter   string
	Tag      string
	Search   string
	Sort     string
	File     string
	Serve    string

	setFlags map[string]bool
	fs       *flag.FlagSet
}

// NewCmdFlags parses os.Args[1:] and returns the populated CmdFlags.
func NewCmdFlags() (*CmdFlags, error) {
	return ParseCmdFlags(os.Args[1:], os.Stderr)
}

// ParseCmdFlags parses an explicit argument slice into CmdFlags.
func ParseCmdFlags(args []string, errOut io.Writer) (*CmdFlags, error) {
	defaultFile := os.Getenv("TODO_FILE")
	if strings.TrimSpace(defaultFile) == "" {
		defaultFile = defaultTodoFile
	}

	cf := &CmdFlags{
		setFlags: make(map[string]bool),
	}
	fs := flag.NewFlagSet("todo", flag.ContinueOnError)
	fs.SetOutput(errOut)
	cf.fs = fs

	fs.StringVar(&cf.Add, "add", "", "Add a new todo with the given title")
	fs.StringVar(&cf.Edit, "edit", "", "Edit a todo: id:new_title (or just id when updating -priority/-tags/-due)")
	fs.IntVar(&cf.Del, "delete", -1, "Delete a todo by index")
	fs.IntVar(&cf.Toggle, "toggle", -1, "Toggle a todo's completed status by index")
	fs.BoolVar(&cf.List, "list", false, "List todos")
	fs.BoolVar(&cf.Clear, "clear", false, "Remove all completed todos")
	fs.StringVar(&cf.Priority, "priority", "", "Priority level (low, medium, high); used with -add/-edit or to filter -list")
	fs.StringVar(&cf.Tags, "tags", "", "Comma-separated tags for -add or -edit (e.g. work,urgent)")
	fs.StringVar(&cf.Due, "due", "", "Due date for -add/-edit (YYYY-MM-DD, YYYY-MM-DD HH:MM, today, tomorrow, +Nd, or none)")
	fs.StringVar(&cf.Filter, "filter", "all", "Filter -list by status: all, pending, or done")
	fs.StringVar(&cf.Tag, "tag", "", "Filter -list by tag")
	fs.StringVar(&cf.Search, "search", "", "Filter -list by text in title or tags")
	fs.StringVar(&cf.Sort, "sort", "index", "Sort -list by: index, priority, due, created, or status")
	fs.StringVar(&cf.File, "file", defaultFile, "Path to the JSON storage file (or set TODO_FILE)")
	fs.StringVar(&cf.Serve, "serve", "", "Start the Web UI server on address (e.g. :8080)")

	fs.Usage = func() {
		fmt.Fprintln(errOut, "CLI Todo - Manage your tasks from the command line")
		fmt.Fprintln(errOut)
		fmt.Fprintln(errOut, "Usage:")
		fmt.Fprintln(errOut, "  todo [flags]")
		fmt.Fprintln(errOut)
		fmt.Fprintln(errOut, "Examples:")
		fmt.Fprintln(errOut, "  todo -add \"Buy milk\" -priority high -tags errands -due tomorrow")
		fmt.Fprintln(errOut, "  todo -list -filter pending -sort priority")
		fmt.Fprintln(errOut, "  todo -toggle 0")
		fmt.Fprintln(errOut, "  todo -edit \"0:Buy oat milk\" -priority low")
		fmt.Fprintln(errOut, "  todo -clear")
		fmt.Fprintln(errOut, "  todo -serve :8080")
		fmt.Fprintln(errOut)
		fmt.Fprintln(errOut, "Flags:")
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		return nil, err
	}

	fs.Visit(func(f *flag.Flag) {
		cf.setFlags[f.Name] = true
	})

	return cf, nil
}

// Execute runs the requested command against todos and reports whether todos were modified.
func (cf *CmdFlags) Execute(todos *Todos, out io.Writer) (bool, error) {
	now := time.Now()
	listImplicit := cf.setFlags["filter"] || cf.setFlags["tag"] || cf.setFlags["search"] || cf.setFlags["sort"]

	switch {
	case cf.Add != "" || cf.setFlags["add"]:
		priority, err := ParsePriority(cf.Priority)
		if err != nil {
			return false, err
		}
		dueAt, err := ParseDueDate(cf.Due, now)
		if err != nil {
			return false, err
		}
		tags := NormalizeTags(cf.Tags)
		if err := todos.add(cf.Add, priority, tags, dueAt); err != nil {
			return false, err
		}
		idx := len(*todos) - 1
		fmt.Fprintf(out, "Added todo #%d: %q [%s]\n", idx, (*todos)[idx].Title, (*todos)[idx].Priority)
		return true, nil

	case cf.Edit != "" || cf.setFlags["edit"]:
		index, newTitle, err := parseEditArg(cf.Edit)
		if err != nil {
			return false, err
		}

		var priorityPtr *Priority
		if cf.setFlags["priority"] {
			p, err := ParsePriority(cf.Priority)
			if err != nil {
				return false, err
			}
			priorityPtr = &p
		}

		var dueAt *time.Time
		clearDue := false
		if cf.setFlags["due"] {
			if strings.EqualFold(strings.TrimSpace(cf.Due), "none") {
				clearDue = true
			} else {
				dueAt, err = ParseDueDate(cf.Due, now)
				if err != nil {
					return false, err
				}
			}
		}

		updateTags := cf.setFlags["tags"]
		tags := NormalizeTags(cf.Tags)

		if newTitle == "" && priorityPtr == nil && !updateTags && !clearDue && dueAt == nil {
			return false, errors.New("nothing to update: provide id:new_title or -priority/-tags/-due")
		}

		if err := todos.edit(index, newTitle, priorityPtr, tags, updateTags, dueAt, clearDue); err != nil {
			return false, err
		}
		fmt.Fprintf(out, "Updated todo #%d: %q\n", index, (*todos)[index].Title)
		return true, nil

	case cf.Toggle != -1 || cf.setFlags["toggle"]:
		updated, err := todos.toggle(cf.Toggle)
		if err != nil {
			return false, err
		}
		state := "pending"
		if updated.Completed {
			state = "done"
		}
		fmt.Fprintf(out, "Marked todo #%d as %s: %q\n", cf.Toggle, state, updated.Title)
		return true, nil

	case cf.Del != -1 || cf.setFlags["delete"]:
		removed, err := todos.delete(cf.Del)
		if err != nil {
			return false, err
		}
		fmt.Fprintf(out, "Deleted todo #%d: %q\n", cf.Del, removed.Title)
		return true, nil

	case cf.Clear:
		removed := todos.clearCompleted()
		fmt.Fprintf(out, "Cleared %d completed todo(s)\n", removed)
		return removed > 0, nil

	case cf.List || listImplicit:
		opts := ListOptions{
			Filter:   cf.Filter,
			Priority: cf.Priority,
			Tag:      cf.Tag,
			Search:   cf.Search,
			SortBy:   cf.Sort,
		}
		if err := todos.printTo(out, opts); err != nil {
			return false, err
		}
		return false, nil

	default:
		if cf.fs != nil {
			cf.fs.Usage()
		}
		return false, errors.New("no command specified")
	}
}

func parseEditArg(raw string) (int, string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, "", errors.New("invalid format for -edit: use id:new_title (or id with -priority/-tags/-due)")
	}
	parts := strings.SplitN(trimmed, ":", 2)
	index, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil {
		return 0, "", fmt.Errorf("invalid index %q for -edit", parts[0])
	}
	if len(parts) == 2 {
		return index, parts[1], nil
	}
	return index, "", nil
}
