package service

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/gabrielcau/ledger-system/internal/domain"
)

type mockAccountRepo struct {
	mu           sync.Mutex
	balances     map[int]int64
	forcedErr    error
	txCalls      int
	lastTransfer domain.Transfer
}

func newMockAccountRepo(initial map[int]int64) *mockAccountRepo {
	copied := make(map[int]int64, len(initial))
	for k, v := range initial {
		copied[k] = v
	}
	return &mockAccountRepo{balances: copied}
}

func (m *mockAccountRepo) TransferTx(_ context.Context, transfer domain.Transfer) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.txCalls++
	m.lastTransfer = transfer

	if m.forcedErr != nil {
		return m.forcedErr
	}

	fromBal, ok := m.balances[transfer.FromAccountID]
	if !ok {
		return domain.ErrAccountNotFound
	}
	if _, ok := m.balances[transfer.ToAccountID]; !ok {
		return domain.ErrAccountNotFound
	}
	if fromBal < transfer.Amount {
		return domain.ErrInsufficientFunds
	}

	m.balances[transfer.FromAccountID] -= transfer.Amount
	m.balances[transfer.ToAccountID] += transfer.Amount
	return nil
}

func (m *mockAccountRepo) GetBalance(_ context.Context, id int) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.forcedErr != nil {
		return 0, m.forcedErr
	}
	bal, ok := m.balances[id]
	if !ok {
		return 0, domain.ErrAccountNotFound
	}
	return bal, nil
}

func TestLedgerService_Transfer_Validation(t *testing.T) {
	tests := []struct {
		name    string
		fromID  int
		toID    int
		amount  int64
		wantErr error
	}{
		{
			name:    "zero amount",
			fromID:  1,
			toID:    2,
			amount:  0,
			wantErr: domain.ErrInvalidAmount,
		},
		{
			name:    "negative amount",
			fromID:  1,
			toID:    2,
			amount:  -100,
			wantErr: domain.ErrInvalidAmount,
		},
		{
			name:    "same source and destination account",
			fromID:  1,
			toID:    1,
			amount:  500,
			wantErr: domain.ErrSameAccount,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := newMockAccountRepo(map[int]int64{1: 1000, 2: 500})
			svc := NewLedgerService(repo)

			err := svc.Transfer(context.Background(), tc.fromID, tc.toID, tc.amount)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("expected error %v, got %v", tc.wantErr, err)
			}
			if repo.txCalls != 0 {
				t.Fatalf("expected repository not to be called on validation failure, got %d calls", repo.txCalls)
			}
		})
	}
}

func TestLedgerService_Transfer_RepositoryOutcomes(t *testing.T) {
	unexpectedErr := errors.New("connection reset")

	tests := []struct {
		name        string
		initial     map[int]int64
		forcedErr   error
		fromID      int
		toID        int
		amount      int64
		wantErr     error
		wantFromBal int64
		wantToBal   int64
	}{
		{
			name:        "successful transfer",
			initial:     map[int]int64{1: 10000, 2: 0},
			fromID:      1,
			toID:        2,
			amount:      2500,
			wantErr:     nil,
			wantFromBal: 7500,
			wantToBal:   2500,
		},
		{
			name:        "insufficient funds",
			initial:     map[int]int64{1: 100, 2: 0},
			fromID:      1,
			toID:        2,
			amount:      500,
			wantErr:     domain.ErrInsufficientFunds,
			wantFromBal: 100,
			wantToBal:   0,
		},
		{
			name:        "missing destination account",
			initial:     map[int]int64{1: 1000},
			fromID:      1,
			toID:        99,
			amount:      100,
			wantErr:     domain.ErrAccountNotFound,
			wantFromBal: 1000,
		},
		{
			name:        "unexpected repository failure",
			initial:     map[int]int64{1: 1000, 2: 0},
			forcedErr:   unexpectedErr,
			fromID:      1,
			toID:        2,
			amount:      100,
			wantErr:     unexpectedErr,
			wantFromBal: 1000,
			wantToBal:   0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := newMockAccountRepo(tc.initial)
			repo.forcedErr = tc.forcedErr
			svc := NewLedgerService(repo)

			err := svc.Transfer(context.Background(), tc.fromID, tc.toID, tc.amount)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("expected error %v, got %v", tc.wantErr, err)
			}
			if repo.txCalls != 1 {
				t.Fatalf("expected 1 repository call, got %d", repo.txCalls)
			}
			if repo.lastTransfer.FromAccountID != tc.fromID || repo.lastTransfer.ToAccountID != tc.toID || repo.lastTransfer.Amount != tc.amount {
				t.Fatalf("unexpected transfer payload forwarded: %+v", repo.lastTransfer)
			}
			if got := repo.balances[tc.fromID]; got != tc.wantFromBal {
				t.Fatalf("expected from balance %d, got %d", tc.wantFromBal, got)
			}
			if _, hasTo := tc.initial[tc.toID]; hasTo {
				if got := repo.balances[tc.toID]; got != tc.wantToBal {
					t.Fatalf("expected to balance %d, got %d", tc.wantToBal, got)
				}
			}
		})
	}
}

func TestLedgerService_Transfer_Concurrent(t *testing.T) {
	const (
		workers            = 50
		transfersPerWorker = 20
		initialTotal       = int64(10000)
	)

	repo := newMockAccountRepo(map[int]int64{1: 5000, 2: 5000})
	svc := NewLedgerService(repo)

	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			for j := 0; j < transfersPerWorker; j++ {
				from, to := 1, 2
				if j%2 == 1 {
					from, to = 2, 1
				}
				if err := svc.Transfer(context.Background(), from, to, 10); err != nil {
					t.Errorf("unexpected concurrent transfer error: %v", err)
				}
			}
		}()
	}
	wg.Wait()

	bal1, err := svc.GetBalance(context.Background(), 1)
	if err != nil {
		t.Fatalf("failed to get balance for account 1: %v", err)
	}
	bal2, err := svc.GetBalance(context.Background(), 2)
	if err != nil {
		t.Fatalf("failed to get balance for account 2: %v", err)
	}
	if bal1+bal2 != initialTotal {
		t.Fatalf("balance invariant violated: got %d + %d = %d, want %d", bal1, bal2, bal1+bal2, initialTotal)
	}
}

func TestLedgerService_GetBalance(t *testing.T) {
	repo := newMockAccountRepo(map[int]int64{1: 4200})
	svc := NewLedgerService(repo)

	bal, err := svc.GetBalance(context.Background(), 1)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if bal != 4200 {
		t.Fatalf("expected balance 4200, got %d", bal)
	}

	_, err = svc.GetBalance(context.Background(), 999)
	if !errors.Is(err, domain.ErrAccountNotFound) {
		t.Fatalf("expected ErrAccountNotFound, got %v", err)
	}
}
