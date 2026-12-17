package report

import (
	"encoding/json"
	"io"
)

const Schema = "ssot-lint/v1"

type Violation struct {
	Rule string `json:"rule"`
	File string `json:"file,omitempty"`
	Line int    `json:"line,omitempty"`
	Msg  string `json:"msg"`
}

type Report struct {
	Schema     string      `json:"schema"`
	Command    string      `json:"command"`
	OK         bool        `json:"ok"`
	Violations []Violation `json:"violations"`
	NotRun     []string    `json:"not_run,omitempty"`
	Error      string      `json:"error,omitempty"`
	Version    string      `json:"version,omitempty"`
}

type OutputError struct {
	Err error
}

func (e *OutputError) Error() string { return e.Err.Error() }

func (e *OutputError) Unwrap() error { return e.Err }

func New(command string) Report {
	return Report{
		Schema:     Schema,
		Command:    command,
		Violations: []Violation{},
	}
}

func (r Report) WriteJSON(w io.Writer) error {
	if r.Schema == "" {
		r.Schema = Schema
	}
	if r.Violations == nil {
		r.Violations = []Violation{}
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(r); err != nil {
		return &OutputError{Err: err}
	}
	return nil
}
