package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
)

// Storage persists a value of type T as formatted JSON on disk.
type Storage[T any] struct {
	FileName string
}

// NewStorage creates a Storage instance targeting fileName.
func NewStorage[T any](fileName string) *Storage[T] {
	return &Storage[T]{FileName: fileName}
}

// Save marshals data as indented JSON and writes it to FileName.
func (s *Storage[T]) Save(data T) error {
	fileData, err := json.MarshalIndent(data, "", "    ")
	if err != nil {
		return err
	}

	return os.WriteFile(s.FileName, fileData, 0644)
}

// Load reads JSON from FileName into data. A missing or empty file is treated
// as an empty initial state without error.
func (s *Storage[T]) Load(data *T) error {
	fileData, err := os.ReadFile(s.FileName)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}

	if len(bytes.TrimSpace(fileData)) == 0 {
		return nil
	}

	return json.Unmarshal(fileData, data)
}
