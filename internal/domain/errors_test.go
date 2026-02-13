package domain

import (
	"testing"
)

func TestDomainError_Error(t *testing.T) {
	err := NewError(CodeInternalError, "something broke")
	want := "[-32603] something broke"
	if err.Error() != want {
		t.Errorf("got %q, want %q", err.Error(), want)
	}
}

func TestErrObservationNotFound(t *testing.T) {
	err := ErrObservationNotFound("abc-123")
	if err.Code != CodeObservationNotFound {
		t.Errorf("code = %d, want %d", err.Code, CodeObservationNotFound)
	}
	if err.Message != "observation not found: abc-123" {
		t.Errorf("message = %q", err.Message)
	}
}

func TestErrIndexNotFound(t *testing.T) {
	err := ErrIndexNotFound("pageindex")
	if err.Code != CodeIndexNotFound {
		t.Errorf("code = %d, want %d", err.Code, CodeIndexNotFound)
	}
}

func TestErrItemNotFound(t *testing.T) {
	err := ErrItemNotFound("pageindex", "page-1")
	if err.Code != CodeItemNotFound {
		t.Errorf("code = %d, want %d", err.Code, CodeItemNotFound)
	}
}

func TestErrPageNotFound(t *testing.T) {
	err := ErrPageNotFound("page-1")
	if err.Code != CodePageNotFound {
		t.Errorf("code = %d, want %d", err.Code, CodePageNotFound)
	}
}

func TestErrBuildInProgress(t *testing.T) {
	err := ErrBuildInProgress("pageindex")
	if err.Code != CodeBuildInProgress {
		t.Errorf("code = %d, want %d", err.Code, CodeBuildInProgress)
	}
}

func TestErrPayloadTooLarge(t *testing.T) {
	err := ErrPayloadTooLarge()
	if err.Code != CodePayloadTooLarge {
		t.Errorf("code = %d, want %d", err.Code, CodePayloadTooLarge)
	}
}

func TestErrDBUnavailable(t *testing.T) {
	err := ErrDBUnavailable()
	if err.Code != CodeDBUnavailable {
		t.Errorf("code = %d, want %d", err.Code, CodeDBUnavailable)
	}
}

func TestErrDBSizeExceeded(t *testing.T) {
	err := ErrDBSizeExceeded()
	if err.Code != CodeDBSizeExceeded {
		t.Errorf("code = %d, want %d", err.Code, CodeDBSizeExceeded)
	}
}

func TestErrInvalidParams(t *testing.T) {
	err := ErrInvalidParams("bad query")
	if err.Code != CodeInvalidParams {
		t.Errorf("code = %d, want %d", err.Code, CodeInvalidParams)
	}
}
