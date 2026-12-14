package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTodoServerAPIAndUI(t *testing.T) {
	store := NewStorage[Todos](filepath.Join(t.TempDir(), "todos.json"))
	srv := NewTodoServer(store)
	handler := srv.Handler()

	// 1. GET / serves embedded HTML
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "CLI Todo") {
		t.Fatalf("GET / failed: code=%d body=%q", rec.Code, rec.Body.String())
	}

	// 2. POST /api/todos creates a todo
	body := `{"title":"Ship Web UI","priority":"high","tags":"go,web","due":"tomorrow"}`
	req = httptest.NewRequest(http.MethodPost, "/api/todos", bytes.NewBufferString(body))
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/todos failed: code=%d body=%s", rec.Code, rec.Body.String())
	}

	// 3. GET /api/todos lists it
	req = httptest.NewRequest(http.MethodGet, "/api/todos?filter=pending", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/todos failed: code=%d", rec.Code)
	}
	var listed listResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if listed.Total != 1 || listed.Pending != 1 || len(listed.Items) != 1 || listed.Items[0].Title != "Ship Web UI" {
		t.Fatalf("unexpected list response: %+v", listed)
	}

	// 4. PUT /api/todos/0 updates it
	req = httptest.NewRequest(http.MethodPut, "/api/todos/0", bytes.NewBufferString(`{"title":"Shipped Web UI","priority":"low","due":""}`))
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/todos/0 failed: code=%d body=%s", rec.Code, rec.Body.String())
	}

	// 5. POST /api/todos/0/toggle marks it done
	req = httptest.NewRequest(http.MethodPost, "/api/todos/0/toggle", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/todos/0/toggle failed: code=%d body=%s", rec.Code, rec.Body.String())
	}

	// 6. POST /api/todos/clear removes completed todo
	req = httptest.NewRequest(http.MethodPost, "/api/todos/clear", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"cleared":1`) {
		t.Fatalf("POST /api/todos/clear failed: code=%d body=%s", rec.Code, rec.Body.String())
	}

	// 7. DELETE /api/todos/0 on empty list returns 404
	req = httptest.NewRequest(http.MethodDelete, "/api/todos/0", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 deleting missing todo, got %d", rec.Code)
	}
}

