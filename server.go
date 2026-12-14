package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed web/index.html
var webAssets embed.FS

// TodoServer serves the embedded Web UI and JSON REST API backed by Storage.
type TodoServer struct {
	storage *Storage[Todos]
	mu      sync.Mutex
}

// NewTodoServer creates a TodoServer using the provided storage.
func NewTodoServer(storage *Storage[Todos]) *TodoServer {
	return &TodoServer{storage: storage}
}

// Handler returns the configured http.Handler for all UI and API routes.
func (s *TodoServer) Handler() http.Handler {
	mux := http.NewServeMux()

	webFS, err := fs.Sub(webAssets, "web")
	if err != nil {
		panic(err)
	}
	mux.Handle("GET /", http.FileServer(http.FS(webFS)))

	mux.HandleFunc("GET /api/todos", s.handleList)
	mux.HandleFunc("POST /api/todos", s.handleCreate)
	mux.HandleFunc("POST /api/todos/clear", s.handleClear)
	mux.HandleFunc("POST /api/todos/{id}/toggle", s.handleToggle)
	mux.HandleFunc("PUT /api/todos/{id}", s.handleUpdate)
	mux.HandleFunc("DELETE /api/todos/{id}", s.handleDelete)

	return mux
}

// ListenAndServe starts the HTTP server on addr (e.g. ":8080").
func (s *TodoServer) ListenAndServe(addr string) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	displayAddr := addr
	if strings.HasPrefix(displayAddr, ":") {
		displayAddr = "localhost" + displayAddr
	}
	fmt.Printf("CLI Todo Web UI running at http://%s (storage: %s)\n", displayAddr, s.storage.FileName)
	return http.Serve(ln, s.Handler())
}

type todoItemResponse struct {
	Index int `json:"index"`
	Todo
}

type listResponse struct {
	Items   []todoItemResponse `json:"items"`
	Total   int                `json:"total"`
	Pending int                `json:"pending"`
	Done    int                `json:"done"`
}

type createTodoRequest struct {
	Title    string `json:"title"`
	Priority string `json:"priority"`
	Tags     string `json:"tags"`
	Due      string `json:"due"`
}

type updateTodoRequest struct {
	Title    *string `json:"title"`
	Priority *string `json:"priority"`
	Tags     *string `json:"tags"`
	Due      *string `json:"due"`
}

func (s *TodoServer) loadTodos() (Todos, error) {
	var todos Todos
	if err := s.storage.Load(&todos); err != nil {
		return nil, err
	}
	return todos, nil
}

func (s *TodoServer) handleList(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()

	todos, err := s.loadTodos()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	q := r.URL.Query()
	opts := ListOptions{
		Filter:   q.Get("filter"),
		Priority: q.Get("priority"),
		Tag:      q.Get("tag"),
		Search:   q.Get("search"),
		SortBy:   q.Get("sort"),
	}

	filtered, err := todos.filterAndSort(opts)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	items := make([]todoItemResponse, 0, len(filtered))
	for _, it := range filtered {
		if it.Todo.Priority == "" {
			it.Todo.Priority = PriorityMedium
		}
		items = append(items, todoItemResponse{Index: it.Index, Todo: it.Todo})
	}

	pending, done := 0, 0
	for _, t := range todos {
		if t.Completed {
			done++
		} else {
			pending++
		}
	}

	writeJSON(w, http.StatusOK, listResponse{
		Items:   items,
		Total:   len(todos),
		Pending: pending,
		Done:    done,
	})
}

func (s *TodoServer) handleCreate(w http.ResponseWriter, r *http.Request) {
	var req createTodoRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	priority, err := ParsePriority(req.Priority)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	dueAt, err := ParseDueDate(req.Due, time.Now())
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	tags := NormalizeTags(req.Tags)

	s.mu.Lock()
	defer s.mu.Unlock()

	todos, err := s.loadTodos()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if err := todos.add(req.Title, priority, tags, dueAt); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	if err := s.storage.Save(todos); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	idx := len(todos) - 1
	writeJSON(w, http.StatusCreated, todoItemResponse{Index: idx, Todo: todos[idx]})
}

func (s *TodoServer) handleToggle(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDParam(w, r)
	if !ok {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	todos, err := s.loadTodos()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	updated, err := todos.toggle(id)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, err.Error())
		return
	}

	if err := s.storage.Save(todos); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, todoItemResponse{Index: id, Todo: updated})
}

func (s *TodoServer) handleUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDParam(w, r)
	if !ok {
		return
	}

	var req updateTodoRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	var title string
	if req.Title != nil {
		title = *req.Title
		if strings.TrimSpace(title) == "" {
			writeJSONError(w, http.StatusBadRequest, "title cannot be empty")
			return
		}
	}

	var priorityPtr *Priority
	if req.Priority != nil {
		p, err := ParsePriority(*req.Priority)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		priorityPtr = &p
	}

	var tags []string
	updateTags := false
	if req.Tags != nil {
		updateTags = true
		tags = NormalizeTags(*req.Tags)
	}

	var dueAt *time.Time
	clearDue := false
	if req.Due != nil {
		rawDue := strings.TrimSpace(*req.Due)
		if rawDue == "" || strings.EqualFold(rawDue, "none") {
			clearDue = true
		} else {
			var err error
			dueAt, err = ParseDueDate(rawDue, time.Now())
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return
			}
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	todos, err := s.loadTodos()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if err := todos.edit(id, title, priorityPtr, tags, updateTags, dueAt, clearDue); err != nil {
		writeJSONError(w, http.StatusNotFound, err.Error())
		return
	}

	if err := s.storage.Save(todos); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, todoItemResponse{Index: id, Todo: todos[id]})
}

func (s *TodoServer) handleDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDParam(w, r)
	if !ok {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	todos, err := s.loadTodos()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	removed, err := todos.delete(id)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, err.Error())
		return
	}

	if err := s.storage.Save(todos); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, todoItemResponse{Index: id, Todo: removed})
}

func (s *TodoServer) handleClear(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()

	todos, err := s.loadTodos()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	removed := todos.clearCompleted()
	if removed > 0 {
		if err := s.storage.Save(todos); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}

	writeJSON(w, http.StatusOK, map[string]int{"cleared": removed})
}

func parseIDParam(w http.ResponseWriter, r *http.Request) (int, bool) {
	raw := r.PathValue("id")
	id, err := strconv.Atoi(raw)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("invalid todo id %q", raw))
		return 0, false
	}
	return id, true
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

