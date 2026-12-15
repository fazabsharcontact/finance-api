package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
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
	Type       string `json:"type"`
	Category   string `json:"category"`
	Amount     int64  `json:"amount"`
	Note       string `json:"note"`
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
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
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

	if req.Category == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "category is required"})
		return
	}

	if req.Amount <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "amount must be greater than 0"})
		return
	}

	occurredAt := time.Now().UTC()
	if strings.TrimSpace(req.OccurredAt) != "" {
		parsed, err := parseFlexibleTime(req.OccurredAt, false)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid occurred_at: " + err.Error()})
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
		&tx.UserID,
		&tx.Type,
		&tx.Category,
		&tx.Amount,
		&tx.Note,
		&tx.OccurredAt,
		&tx.CreatedAt,
	)
	if err != nil {
		log.Printf("create transaction db error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to create transaction"})
		return
	}

	writeJSON(w, http.StatusCreated, tx)
}

func (h *TransactionHandler) List(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}

	q := r.URL.Query()

	conditions := []string{"user_id = $1"}
	args := []any{userID}
	argIdx := 2

	if txType := strings.ToLower(strings.TrimSpace(q.Get("type"))); txType != "" {
		if txType != "income" && txType != "expense" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "type must be 'income' or 'expense'"})
			return
		}

		conditions = append(conditions, fmt.Sprintf("type = $%d", argIdx))
		args = append(args, txType)
		argIdx++
	}

	if fromRaw := q.Get("from"); strings.TrimSpace(fromRaw) != "" {
		fromTime, err := parseFlexibleTime(fromRaw, false)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid 'from' date: " + err.Error()})
			return
		}

		conditions = append(conditions, fmt.Sprintf("occurred_at >= $%d", argIdx))
		args = append(args, fromTime)
		argIdx++
	}

	if toRaw := q.Get("to"); strings.TrimSpace(toRaw) != "" {
		toTime, err := parseFlexibleTime(toRaw, true)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid 'to' from date: " + err.Error()})
			return
		}

		conditions = append(conditions, fmt.Sprintf("occurred_at <= $%d", argIdx))
		args = append(args, toTime)
		argIdx++
	}

	query := fmt.Sprintf(`
		SELECT id, user_id, type, category, amount, note, occurred_at, created_at
		FROM transactions
		WHERE %s
		ORDER BY occurred_at DESC, id DESC
	`, strings.Join(conditions, " AND "))

	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	rows, err := h.db.Query(ctx, query, args...)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to query transactions"})
		return
	}

	defer rows.Close()

	items := make([]model.Transaction, 0)
	for rows.Next() {
		var item model.Transaction
		if err := rows.Scan(
			&item.ID,
			&item.UserID,
			&item.Type,
			&item.Category,
			&item.Amount,
			&item.Note,
			&item.OccurredAt,
			&item.CreatedAt,
		); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to scan transaction"})
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "error iterating transactions"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"data":  items,
		"count": len(items),
	})
}

func (h *TransactionHandler) Delete(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid transaction id"})
		return
	}

	idStr := r.PathValue("id")
	txID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || txID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid transaction id"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	var deletedID int64
	err = h.db.QueryRow(ctx, `
		DELETE FROM transactions
		WHERE id = $1 AND user_id = $2
		RETURNING id
	`, txID, userID).Scan(&deletedID)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "transaction not found"})
			return
		}

		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to delete transaction"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"deleted": true,
		"id":      deletedID,
	})
}

func (h *TransactionHandler) Summary(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}

	q := r.URL.Query()
	conditions := []string{"user_id = $1"}
	args := []any{userID}
	argIdx := 2

	if fromRaw := q.Get("from"); strings.TrimSpace(fromRaw) != "" {
		fromTime, err := parseFlexibleTime(fromRaw, false)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid 'from' date: " + err.Error()})
			return
		}

		conditions = append(conditions, fmt.Sprintf("occurred_at <= $%d", argIdx))
		args = append(args, fromTime)
		argIdx++
	}

	query := fmt.Sprintf(`
		SELECT
			COALESCE(SUM(CASE WHEN type = 'income' THEN amount ELSE 0 END), 0) AS total_income,
			COALESCE(SUM(CASE WHEN type = 'expense' THEN amount ELSE 0 END), 0) AS total_expense
		FROM transactions
		WHERE %s
	`, strings.Join(conditions, " AND "))

	var res model.SummaryResponse
	err := h.db.QueryRow(r.Context(), query, args...).Scan(&res.TotalIncome, &res.TotalExpense)
	if err != nil {
		log.Printf("summary db error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to fetch summary"})
		return
	}

	res.Balance = res.TotalIncome - res.TotalExpense
	writeJSON(w, http.StatusOK, res)
}
