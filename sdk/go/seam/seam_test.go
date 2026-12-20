package seam

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestSeamNilBaseFailsFast(t *testing.T) {
	s := NewSeam[string, int]("test.nil-base", nil)
	_, err := s.Invoke(context.Background(), "hello")
	if err == nil || !errors.Is(err, ErrNoBaseHandler) || !strings.Contains(err.Error(), "seam has no base implementation") {
		t.Fatalf("expected ErrNoBaseHandler ('seam has no base implementation'), got %v", err)
	}

	// Setting a valid base restores normal execution; undoing returns to fail-fast nil base
	undo := s.SetBase(func(_ context.Context, req string) (int, error) {
		return len(req), nil
	})
	v, err := s.Invoke(context.Background(), "hello")
	if err != nil || v != 5 {
		t.Fatalf("expected 5, got %d err=%v", v, err)
	}
	undo()
	if _, err := s.Invoke(context.Background(), "hello"); !errors.Is(err, ErrNoBaseHandler) {
		t.Fatalf("expected ErrNoBaseHandler after undo, got %v", err)
	}
}
