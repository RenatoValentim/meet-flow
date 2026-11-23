package secretbox_test

import (
	"bytes"
	"crypto/rand"
	"errors"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/secretbox"
)

func newBox(t *testing.T) *secretbox.Box {
	t.Helper()
	box, err := secretbox.New(bytes.Repeat([]byte{7}, secretbox.KeySize), rand.Reader)
	if err != nil {
		t.Fatalf("new box: %v", err)
	}
	return box
}

func TestOpenReturnsWhatWasSealed(t *testing.T) {
	box := newBox(t)
	sealed, err := box.Seal([]byte("secret"), []byte("owner"))
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	opened, err := box.Open(sealed, []byte("owner"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if string(opened) != "secret" {
		t.Errorf("opened = %q", opened)
	}
	if bytes.Contains(sealed, []byte("secret")) {
		t.Error("sealed value contains the plaintext")
	}
}

func TestOpenRefusesAnotherOwner(t *testing.T) {
	box := newBox(t)
	sealed, err := box.Seal([]byte("secret"), []byte("owner"))
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	if _, err := box.Open(sealed, []byte("intruder")); !errors.Is(err, secretbox.ErrCannotOpen) {
		t.Errorf("error = %v", err)
	}
}

func TestOpenRefusesAnotherKey(t *testing.T) {
	sealed, err := newBox(t).Seal([]byte("secret"), []byte("owner"))
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	other, err := secretbox.New(bytes.Repeat([]byte{8}, secretbox.KeySize), rand.Reader)
	if err != nil {
		t.Fatalf("new box: %v", err)
	}
	if _, err := other.Open(sealed, []byte("owner")); !errors.Is(err, secretbox.ErrCannotOpen) {
		t.Errorf("error = %v", err)
	}
}

func TestOpenRefusesTruncatedInput(t *testing.T) {
	if _, err := newBox(t).Open([]byte("short"), []byte("owner")); !errors.Is(err, secretbox.ErrCannotOpen) {
		t.Errorf("error = %v", err)
	}
}

func TestSealingTwiceDiffers(t *testing.T) {
	box := newBox(t)
	first, err := box.Seal([]byte("secret"), []byte("owner"))
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	second, err := box.Seal([]byte("secret"), []byte("owner"))
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	if bytes.Equal(first, second) {
		t.Error("two seals of one value are identical")
	}
}

func TestNewRefusesAKeyOfTheWrongSize(t *testing.T) {
	for _, size := range []int{0, 16, 31, 33} {
		if _, err := secretbox.New(make([]byte, size), rand.Reader); !errors.Is(err, secretbox.ErrInvalidKey) {
			t.Errorf("size %d: error = %v", size, err)
		}
	}
}

type brokenRandomness struct{}

func (brokenRandomness) Read([]byte) (int, error) {
	return 0, errors.New("no entropy")
}

func TestSealReportsBrokenRandomness(t *testing.T) {
	box, err := secretbox.New(bytes.Repeat([]byte{7}, secretbox.KeySize), brokenRandomness{})
	if err != nil {
		t.Fatalf("new box: %v", err)
	}
	if _, err := box.Seal([]byte("secret"), []byte("owner")); err == nil {
		t.Error("seal succeeded without randomness")
	}
}
