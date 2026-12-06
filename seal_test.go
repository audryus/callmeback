package callmeback_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/audryus/callmeback"
)

func sealer(t *testing.T, key byte) *callmeback.Sealer {
	t.Helper()
	s, err := callmeback.NewSealer(bytes.Repeat([]byte{key}, 32))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSealedSecretOpensOnlyForItsOwnRow(t *testing.T) {
	s := sealer(t, 1)
	sealed := s.Seal([]byte("Bearer top-secret"), "row-a")

	plain, err := s.Open(sealed, "row-a")
	if err != nil || string(plain) != "Bearer top-secret" {
		t.Fatalf("Open(row-a) = %q, %v", plain, err)
	}
	if _, err := s.Open(sealed, "row-b"); !errors.Is(err, callmeback.ErrUnsealable) {
		t.Fatalf("copied to another row: err = %v, want ErrUnsealable", err)
	}
}

func TestSealedSecretDoesNotOpenUnderAnotherKey(t *testing.T) {
	sealed := sealer(t, 1).Seal([]byte("secret"), "row")
	if _, err := sealer(t, 2).Open(sealed, "row"); !errors.Is(err, callmeback.ErrUnsealable) {
		t.Fatalf("err = %v, want ErrUnsealable", err)
	}
}

func TestEachPurposeGetsItsOwnKey(t *testing.T) {
	root := bytes.Repeat([]byte{1}, 32)
	a, _ := callmeback.DeriveKey(root, "sessions")
	b, _ := callmeback.DeriveKey(root, "forwards")
	if bytes.Equal(a, b) || bytes.Equal(a, root) {
		t.Fatal("derived keys must differ from each other and from the root key")
	}
}
