# CLI Todo

A command-line and web-based todo manager written in Go, built with a focus on learning Go fundamentals including structs, slices, generics, flag parsing, file persistence, HTTP servers, embedded assets, and unit testing.

## Screenshots

### CLI Table Output

![CLI Table](docs/screenshots/cli.jpg)

### Web UI (Board View)

![Web UI](docs/screenshots/web-ui.png)

## Features

- **CLI Management**: Add, edit, toggle, delete, clear completed, filter, search, and sort tasks from the terminal.
- **Priorities, Tags, and Due Dates**: Assign `low`, `medium`, or `high` priority, comma-separated tags, and due dates (`YYYY-MM-DD`, `YYYY-MM-DD HH:MM`, `today`, `tomorrow`, or `+Nd`).
- **JSON Persistence**: Generic `Storage[T]` persists tasks to `todos.json` (or a custom path via `-file` or `TODO_FILE`).
- **Embedded Web UI**: Built-in HTTP server (`-serve :8080`) serving a self-contained dashboard with List and Board views, theme switcher, search, filters, and REST API endpoints.
- **Unit & HTTP Tests**: Automated tests covering core todo operations, storage, CLI flags, and HTTP handlers.

## Getting Started

### Prerequisites

- Go 1.22+ (uses method-based `net/http` routing)

### Build

```bash
go build -o todo .
```

Or run directly without building a binary:

```bash
go run . -list
```

## CLI Usage

```text
todo [flags]
```

### Common Commands

```bash
# Show help and all flags
./todo -h

# Add tasks
./todo -add "Buy milk"
./todo -add "Finish report" -priority high -tags work,urgent -due tomorrow
./todo -add "Call dentist" -priority low -due +3d

# List, filter, search, and sort
./todo -list
./todo -list -filter pending -sort priority
./todo -list -tag work
./todo -list -search "milk"
./todo -list -priority high -sort due

# Toggle completion by index
./todo -toggle 0

# Edit title and/or metadata
./todo -edit "0:Buy oat milk"
./todo -edit "0:Buy oat milk" -priority low -tags groceries
./todo -edit "0" -due none

# Delete a task or clear all completed tasks
./todo -delete 0
./todo -clear

# Use a custom JSON file
./todo -file work.json -list
TODO_FILE=work.json ./todo -list
```

## Web UI

Start the embedded web server:

```bash
./todo -serve :8080
```

Then open `http://localhost:8080` in your browser. Both the CLI and the Web UI read from and write to the same JSON file.

### REST API Endpoints

| Method | Endpoint | Description |
| --- | --- | --- |
| `GET` | `/` | Serves the embedded Web UI |
| `GET` | `/api/todos` | Lists todos (supports `filter`, `priority`, `tag`, `search`, `sort`) |
| `POST` | `/api/todos` | Creates a new todo |
| `PUT` | `/api/todos/{id}` | Updates a todo by index |
| `POST` | `/api/todos/{id}/toggle` | Toggles completion status |
| `DELETE` | `/api/todos/{id}` | Deletes a todo by index |
| `POST` | `/api/todos/clear` | Removes all completed todos |

## Running Tests

```bash
go test -v ./...
```

