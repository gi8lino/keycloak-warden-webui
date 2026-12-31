package response

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProblem(t *testing.T) {
	t.Parallel()

	t.Run("preserves field validation errors in the JSON contract", func(t *testing.T) {
		t.Parallel()

		recorder := httptest.NewRecorder()
		Problem(recorder, http.StatusBadRequest, "Invalid input", FieldProblem{Field: "username", Message: "Required"}, FieldProblem{Field: "password", Message: "Too short"})

		assert.Equal(t, http.StatusBadRequest, recorder.Code)
		assert.Contains(t, recorder.Header().Get("Content-Type"), "application/json")
		assert.JSONEq(t, `{"error":"Invalid input","problems":{"username":"Required","password":"Too short"}}`, recorder.Body.String())
	})

	t.Run("returns an empty object when no fields are invalid", func(t *testing.T) {
		t.Parallel()

		recorder := httptest.NewRecorder()
		Problem(recorder, http.StatusForbidden, "Forbidden")

		assert.Equal(t, http.StatusForbidden, recorder.Code)
		assert.JSONEq(t, `{"error":"Forbidden","problems":{}}`, recorder.Body.String())
	})
}

func TestInternalServerError(t *testing.T) {
	t.Parallel()

	t.Run("does not disclose internal diagnostics to the browser", func(t *testing.T) {
		t.Parallel()

		recorder := httptest.NewRecorder()
		writer := NewRequestWriter(recorder, httptest.NewRequest(http.MethodGet, "/", nil))
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		InternalServerError(logger, writer, errors.New("private database failure"))

		assert.Equal(t, http.StatusInternalServerError, recorder.Code)
		var problem map[string]any
		require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &problem))
		assert.Contains(t, problem["error"], "Reference:")
		assert.NotContains(t, recorder.Body.String(), "private database failure")
	})

	t.Run("does not overwrite an already committed response", func(t *testing.T) {
		t.Parallel()

		recorder := httptest.NewRecorder()
		writer := NewRequestWriter(recorder, httptest.NewRequest(http.MethodGet, "/", nil))
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		writer.WriteHeader(http.StatusAccepted)
		_, err := writer.Write([]byte("already sent"))
		require.NoError(t, err)

		InternalServerError(logger, writer, errors.New("late failure"))

		assert.Equal(t, http.StatusAccepted, recorder.Code)
		assert.Equal(t, "already sent", recorder.Body.String())
	})
}
