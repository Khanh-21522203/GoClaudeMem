package pipeline

import (
	"sync"
	"sync/atomic"

	"GoClaudeMem/internal/domain"
)

// RingBuffer is a bounded ring buffer for HookEvents.
// Multiple producers may enqueue concurrently. A single consumer (the batcher)
// drains events under a mutex. Overflow drops the oldest unread event.
type RingBuffer struct {
	buf      []domain.HookEvent
	capacity int64
	head     atomic.Int64 // next write position (absolute)
	tail     atomic.Int64 // next read position (absolute)
	dropped  atomic.Int64 // overflow counter
	mu       sync.Mutex   // protects batch drain
}

// NewRingBuffer creates a ring buffer with the given capacity.
func NewRingBuffer(capacity int) *RingBuffer {
	if capacity < 256 {
		capacity = 256
	}
	if capacity > 65536 {
		capacity = 65536
	}
	return &RingBuffer{
		buf:      make([]domain.HookEvent, capacity),
		capacity: int64(capacity),
	}
}

// Enqueue adds an event to the buffer. Never blocks, never fails.
// If the buffer is full, the oldest unread event is dropped.
func (rb *RingBuffer) Enqueue(event domain.HookEvent) {
	for {
		head := rb.head.Load()
		tail := rb.tail.Load()

		if head-tail >= rb.capacity {
			// Buffer full — try to advance tail (drop oldest).
			rb.tail.CompareAndSwap(tail, tail+1)
			rb.dropped.Add(1)
		}

		// Try to claim the slot at head.
		if rb.head.CompareAndSwap(head, head+1) {
			rb.buf[head%rb.capacity] = event
			return
		}
		// CAS failed — another producer won. Retry.
	}
}

// Drain removes up to maxItems events from the buffer and returns them.
// Only one goroutine (the batcher) should call Drain.
func (rb *RingBuffer) Drain(maxItems int) []domain.HookEvent {
	rb.mu.Lock()
	defer rb.mu.Unlock()

	tail := rb.tail.Load()
	head := rb.head.Load()
	available := int(head - tail)
	if available <= 0 {
		return nil
	}
	if available > maxItems {
		available = maxItems
	}

	events := make([]domain.HookEvent, available)
	for i := 0; i < available; i++ {
		events[i] = rb.buf[(tail+int64(i))%rb.capacity]
	}
	rb.tail.Add(int64(available))
	return events
}

// Len returns the current number of events in the buffer.
func (rb *RingBuffer) Len() int {
	head := rb.head.Load()
	tail := rb.tail.Load()
	n := int(head - tail)
	if n < 0 {
		return 0
	}
	return n
}

// Capacity returns the buffer capacity.
func (rb *RingBuffer) Capacity() int {
	return int(rb.capacity)
}

// Dropped returns the total number of events dropped due to overflow.
func (rb *RingBuffer) Dropped() int64 {
	return rb.dropped.Load()
}
