package noptions

import (
	"testing"
	"time"

	"github.com/gstones/moke-kit/orm/nerrors"
)

func TestWithVersionAndAnyVersionConflict(t *testing.T) {
	_, err := NewOptions(WithVersion(1), WithAnyVersion())
	if err == nil {
		t.Fatal("expected conflict error")
	}
	if err != nerrors.ErrAnyVersionConflict {
		t.Fatalf("got %v, want %v", err, nerrors.ErrAnyVersionConflict)
	}
}

func TestDefaultOptions(t *testing.T) {
	o, err := NewOptions()
	if err != nil {
		t.Fatal(err)
	}
	if o.Version != NoVersion || o.AnyVersion {
		t.Fatalf("unexpected defaults: %+v", o)
	}
}

func TestNewOptionsReturnsOptionsAppliedBeforeError(t *testing.T) {
	o, err := NewOptions(WithTTL(time.Minute), WithVersion(1), WithAnyVersion())
	if err != nerrors.ErrAnyVersionConflict {
		t.Fatalf("got error %v, want %v", err, nerrors.ErrAnyVersionConflict)
	}
	if o.TTL != time.Minute || o.Version != 1 || o.AnyVersion {
		t.Fatalf("unexpected options before error: %+v", o)
	}
}
