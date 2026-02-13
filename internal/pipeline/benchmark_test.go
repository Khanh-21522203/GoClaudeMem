package pipeline

import (
	"testing"

	"GoClaudeMem/internal/domain"
)

func BenchmarkRingBufferEnqueue(b *testing.B) {
	rb := NewRingBuffer(1024)
	event := domain.HookEvent{
		Type:      domain.HookUserPromptSubmit,
		SessionID: "bench-sess",
		Timestamp: 1000,
		Payload: domain.UserPromptSubmitPayload{
			PromptSummary: "benchmark event for ring buffer enqueue",
		},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rb.Enqueue(event)
	}
}

func BenchmarkRingBufferDequeue(b *testing.B) {
	rb := NewRingBuffer(1024)
	event := domain.HookEvent{
		Type:      domain.HookUserPromptSubmit,
		SessionID: "bench-sess",
		Timestamp: 1000,
		Payload: domain.UserPromptSubmitPayload{
			PromptSummary: "benchmark event for ring buffer dequeue",
		},
	}

	// Pre-fill.
	for i := 0; i < 1024; i++ {
		rb.Enqueue(event)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rb.Enqueue(event)
		rb.Drain(1)
	}
}
