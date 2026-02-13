package domain

import "fmt"

// Error codes aligned with JSON-RPC 2.0 and extended with domain codes.
const (
	CodeInvalidRequest  = -32600
	CodeMethodNotFound  = -32601
	CodeInvalidParams   = -32602
	CodeInternalError   = -32603
	CodeObservationNotFound = -40001
	CodeIndexNotFound       = -40002
	CodeItemNotFound        = -40003
	CodePageNotFound        = -40004
	CodeBuildInProgress     = -40010
	CodeCompactInProgress   = -40011
	CodePayloadTooLarge     = -40020
	CodeDBUnavailable       = -40030
	CodeDBSizeExceeded      = -40031
)

// DomainError is a structured error with a JSON-RPC-compatible code.
type DomainError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *DomainError) Error() string {
	return fmt.Sprintf("[%d] %s", e.Code, e.Message)
}

func NewError(code int, msg string) *DomainError {
	return &DomainError{Code: code, Message: msg}
}

func ErrObservationNotFound(id string) *DomainError {
	return NewError(CodeObservationNotFound, fmt.Sprintf("observation not found: %s", id))
}

func ErrIndexNotFound(name string) *DomainError {
	return NewError(CodeIndexNotFound, fmt.Sprintf("index not registered: %s", name))
}

func ErrItemNotFound(indexName, id string) *DomainError {
	return NewError(CodeItemNotFound, fmt.Sprintf("item not found in %s: %s", indexName, id))
}

func ErrPageNotFound(pageID string) *DomainError {
	return NewError(CodePageNotFound, fmt.Sprintf("page not found: %s", pageID))
}

func ErrBuildInProgress(indexName string) *DomainError {
	return NewError(CodeBuildInProgress, fmt.Sprintf("build already in progress for: %s", indexName))
}

func ErrCompactInProgress(indexName string) *DomainError {
	return NewError(CodeCompactInProgress, fmt.Sprintf("compaction already in progress for: %s", indexName))
}

func ErrPayloadTooLarge() *DomainError {
	return NewError(CodePayloadTooLarge, "response exceeds max payload size")
}

func ErrDBUnavailable() *DomainError {
	return NewError(CodeDBUnavailable, "database not open or corrupted")
}

func ErrDBSizeExceeded() *DomainError {
	return NewError(CodeDBSizeExceeded, "database size limit reached")
}

func ErrInvalidParams(msg string) *DomainError {
	return NewError(CodeInvalidParams, msg)
}

func ErrInternal(msg string) *DomainError {
	return NewError(CodeInternalError, msg)
}
