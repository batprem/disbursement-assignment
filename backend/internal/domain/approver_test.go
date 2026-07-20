package domain

import (
	"errors"
	"testing"
)

func finance(id int64) User { return User{ID: id, Role: RoleFinance, Active: true} }

func TestResolveInitialApprover(t *testing.T) {
	pool := []User{finance(10), finance(11)}

	t.Run("requester routes to assigned manager", func(t *testing.T) {
		requester := User{ID: 1, Role: RoleRequester}
		mgr := &User{ID: 2, Role: RoleManager, Active: true}
		id, status, err := ResolveInitialApprover(requester, mgr, pool)
		if err != nil {
			t.Fatalf("unexpected err %v", err)
		}
		if id != 2 || status != StatusSubmitted {
			t.Fatalf("got (%d,%q), want (2,submitted)", id, status)
		}
	})

	t.Run("manager with own manager routes to their manager", func(t *testing.T) {
		requester := User{ID: 2, Role: RoleManager}
		mgr := &User{ID: 3, Role: RoleManager, Active: true}
		id, status, err := ResolveInitialApprover(requester, mgr, pool)
		if err != nil {
			t.Fatalf("unexpected err %v", err)
		}
		if id != 3 || status != StatusSubmitted {
			t.Fatalf("got (%d,%q), want (3,submitted)", id, status)
		}
	})

	t.Run("manager without manager routes straight to finance", func(t *testing.T) {
		requester := User{ID: 2, Role: RoleManager}
		id, status, err := ResolveInitialApprover(requester, nil, pool)
		if err != nil {
			t.Fatalf("unexpected err %v", err)
		}
		if id != 10 || status != StatusAwaitingFinance {
			t.Fatalf("got (%d,%q), want (10,awaiting_finance)", id, status)
		}
	})

	t.Run("finance self-request routes to another finance user", func(t *testing.T) {
		requester := finance(10) // is in the pool
		id, status, err := ResolveInitialApprover(requester, nil, pool)
		if err != nil {
			t.Fatalf("unexpected err %v", err)
		}
		if id != 11 || status != StatusAwaitingFinance {
			t.Fatalf("got (%d,%q), want (11,awaiting_finance) — must not self-approve", id, status)
		}
	})

	t.Run("finance self-request with no other finance user errors", func(t *testing.T) {
		requester := finance(10)
		_, _, err := ResolveInitialApprover(requester, nil, []User{finance(10)})
		if !errors.Is(err, ErrNoApprover) {
			t.Fatalf("err = %v, want ErrNoApprover", err)
		}
	})
}

func TestFirstFinanceApprover(t *testing.T) {
	pool := []User{finance(11), finance(10), {ID: 12, Role: RoleManager, Active: true}}
	id, err := FirstFinanceApprover(pool, 0)
	if err != nil || id != 10 {
		t.Fatalf("got (%d,%v), want (10,nil) — lowest finance id", id, err)
	}
	id, err = FirstFinanceApprover(pool, 10)
	if err != nil || id != 11 {
		t.Fatalf("got (%d,%v), want (11,nil) — excluding 10", id, err)
	}
	if _, err := FirstFinanceApprover([]User{finance(10)}, 10); !errors.Is(err, ErrNoApprover) {
		t.Fatalf("err = %v, want ErrNoApprover", err)
	}
}
