package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gabrielcau/ledger-system/internal/domain"
	"github.com/gabrielcau/ledger-system/internal/service"
)

type stubAccountRepo struct {
	transferFn   func(ctx context.Context, transfer domain.Transfer) error
	getBalanceFn func(ctx context.Context, id int) (int64, error)
}

func (s *stubAccountRepo) TransferTx(ctx context.Context, transfer domain.Transfer) error {
	if s.transferFn != nil {
		return s.transferFn(ctx, transfer)
	}
	return nil
}

func (s *stubAccountRepo) GetBalance(ctx context.Context, id int) (int64, error) {
	if s.getBalanceFn != nil {
		return s.getBalanceFn(ctx, id)
	}
	return 0, nil
}

func TestTransferHandler_MakeTransfer(t *testing.T) {
	tests := []struct {
		name           string
		body           string
		repoErr        error
		wantStatus     int
		wantBodySubstr string
	}{
		{
			name:           "invalid json body",
			body:           `{"from":`,
			wantStatus:     http.StatusBadRequest,
			wantBodySubstr: "invalid request body",
		},
		{
			name:           "zero amount",
			body:           `{"from":1,"to":2,"amount":0}`,
			wantStatus:     http.StatusBadRequest,
			wantBodySubstr: domain.ErrInvalidAmount.Error(),
		},
		{
			name:           "negative amount",
			body:           `{"from":1,"to":2,"amount":-50}`,
			wantStatus:     http.StatusBadRequest,
			wantBodySubstr: domain.ErrInvalidAmount.Error(),
		},
		{
			name:           "same account",
			body:           `{"from":1,"to":1,"amount":100}`,
			wantStatus:     http.StatusBadRequest,
			wantBodySubstr: domain.ErrSameAccount.Error(),
		},
		{
			name:           "account not found",
			body:           `{"from":1,"to":999,"amount":100}`,
			repoErr:        domain.ErrAccountNotFound,
			wantStatus:     http.StatusNotFound,
			wantBodySubstr: domain.ErrAccountNotFound.Error(),
		},
		{
			name:           "insufficient funds",
			body:           `{"from":1,"to":2,"amount":999999}`,
			repoErr:        domain.ErrInsufficientFunds,
			wantStatus:     http.StatusUnprocessableEntity,
			wantBodySubstr: domain.ErrInsufficientFunds.Error(),
		},
		{
			name:           "unexpected internal error",
			body:           `{"from":1,"to":2,"amount":100}`,
			repoErr:        errors.New("database timeout"),
			wantStatus:     http.StatusInternalServerError,
			wantBodySubstr: "internal server error",
		},
		{
			name:       "valid transfer",
			body:       `{"from":1,"to":2,"amount":250}`,
			wantStatus: http.StatusOK,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &stubAccountRepo{
				transferFn: func(_ context.Context, _ domain.Transfer) error {
					return tc.repoErr
				},
			}
			svc := service.NewLedgerService(repo)
			handler := NewTransferHandler(svc)

			req := httptest.NewRequest(http.MethodPost, "/transfer", bytes.NewBufferString(tc.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()

			handler.MakeTransfer(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("expected status %d, got %d (body: %s)", tc.wantStatus, rec.Code, rec.Body.String())
			}

			if tc.wantStatus == http.StatusOK {
				var payload map[string]string
				if err := json.NewDecoder(rec.Body).Decode(&payload); err != nil {
					t.Fatalf("failed to decode 200 response JSON: %v", err)
				}
				if payload["status"] != "transfer successful" {
					t.Fatalf("unexpected status message: %q", payload["status"])
				}
				return
			}

			if !strings.Contains(rec.Body.String(), tc.wantBodySubstr) {
				t.Fatalf("expected response body %q to contain %q", rec.Body.String(), tc.wantBodySubstr)
			}
		})
	}
}
