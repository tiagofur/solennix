package handlers

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/tiagofur/solennix-backend/internal/i18n"
	"github.com/tiagofur/solennix-backend/internal/middleware"
)

// writeRecordError answers a failed read, update or delete of one record.
// Clients take a 404 as "this record was deleted", so only a missing record
// (pgx.ErrNoRows, which also covers records of another account) gets it. Any
// other error is logged and answered with a 500 and the generic failedMsg.
func writeRecordError(w http.ResponseWriter, r *http.Request, err error, notFoundMsg, failedMsg string) {
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, notFoundMsg)
		return
	}
	writeServerError(w, r, err, failedMsg)
}

// writeRecordI18nError is writeRecordError with message keys instead of texts.
func writeRecordI18nError(w http.ResponseWriter, r *http.Request, err error, notFoundKey, failedKey string) {
	writeRecordError(w, r, err, i18n.Message(r.Context(), notFoundKey), i18n.Message(r.Context(), failedKey))
}

// writeServerError logs err and answers 500 with the generic failedMsg, so that
// the cause stays in the server log.
func writeServerError(w http.ResponseWriter, r *http.Request, err error, failedMsg string) {
	slog.Error(failedMsg, "error", err, "method", r.Method, "path", r.URL.Path, "user_id", middleware.GetUserID(r.Context()))
	writeError(w, http.StatusInternalServerError, failedMsg)
}
