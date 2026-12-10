package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"finance-api/internal/middleware"
	"finance-api/internal/model"
)

type TransactionHandler struct {
	db *pgxpool.Pool
}

func NewTransactionHandler(db *pgxpool.Pool) *TransactionHandler {
	return &TransactionHandler{db: db}
}

type createTransactionRequest struct {
	Type string `json:"type"`
	Category string `json:"category"`
	Amount int64 `json:"amount"`
	Note string `json:"note"`
	OccurredAt string `json:"occurred_at"`
}

func parseFlexibleTime(raw string, endOfDay bool) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, errors.New("EMPTY TIME")
	}

	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t.UTC(), nil
	}

	if d, err := time.Parse("2006-01-02", raw); err == nil {
		if endOfDay {
			return d.UTC().Add(24*time.Hour - time.Nanosecond), nil
		}

		return d.UTC(), nil
	}

	return time.Time{}, errors.New("USE RFC3339 OR YYYY-MM-DD FORMAT")
}

func (h *TransactionHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}

	var req createTransactionRequest
	if err := json.NewDecoder(r.Body).Decode($req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json body"})
		return
	}

	req.Type = strings.ToLower(strings.TrimSpace(req.Type))
	req.Category = strings.TrimSpace(req.Category)
	req.Note = strings.TrimSpace(req.Note)

	if req.Type != "income" && req.Type != "expense" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "type must be 'income' or 'expense'"})
		return
	}

	id req.Category == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "category is required"})
		return
	}

	if req.Amount <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "amount must be greater than 0"})
		return
	}

	occurredAt := time.Now().UTC()
	if strings.TrimSpace(req.OccurredAt) != "" {
		parsed, err := parseFlexibleTime((req.OccurredAt, false))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid occured_at: " + err.Error()})
			return
		}

		occurredAt = parsed
	}

	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	var tx model.Transaction
	err := h.db.QueryRow(ctx, `
		INSERT INTO transactions (user_id, type, category, amount, note, occurred_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, user_id, type, category, amount, note, occurred_at, created_at
	`, userID, req.Type, req.Category, req.Amount, req.Note, occurredAt).Scan(
		&tx.ID,
		&tx.UserID
		&tx.Type,
		&tx.Category,
		&tx.Amount
		&tx.Note
		&tx.OccurredAt,
		&tx.CreatedAt,
	)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to create transaction"})
		return
	}

	writeJSON(w, http.StatusCreated, tx)
}

