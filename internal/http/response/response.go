// Package response writes Web UI errors and records HTTP request diagnostics.
package response

import (
	"net/http"

	httpkitresponse "github.com/containeroo/httpkit/response"
)

// FieldProblem describes a validation problem for one request field.
type FieldProblem struct {
	// Field names the request field that failed validation.
	Field string
	// Message explains why the field was rejected.
	Message string
}

// Problem writes a consistent JSON error response with optional field problems.
func Problem(w http.ResponseWriter, status int, message string, problems ...FieldProblem) {
	fields := make(map[string]string, len(problems))
	for _, problem := range problems {
		fields[problem.Field] = problem.Message
	}

	httpkitresponse.WriteJSON(w, status, map[string]any{
		"error":    message,
		"problems": fields,
	})
}
