package pipeline

import (
	"sync"
	"testing"

	"GoClaudeMem/internal/domain"
)

func makeEvent(sessionID string, ts int64) domain.HookEvent {
	return domain.HookEvent{
		Type:      domain.HookSessionStart,
		SessionID: sessionID,
		Timestamp: ts,
	}
}

func TestRingBuffer_BasicEnqueueDrain(t *testing.T) {
	rb := NewRingBuffer(256)
	if rb.Len() != 0 {
		t.Errorf("Len = %d, want 0", rb.Len())
	}
	if rb.Capacity() != 256 {
		t.Errorf("Capacity = %d, want 256", rb.Capacity())
	}

	rb.Enqueue(makeEvent("s1", 1))
	rb.Enqueue(makeEvent("s1", 2))
	rb.Enqueue(makeEvent("s1", 3))

	if rb.Len() != 3 {
		t.Errorf("Len = %d, want 3", rb.Len())
	}

	events := rb.Drain(10)
	if len(events) != 3 {
		t.Fatalf("Drain returned %d events, want 3", len(events))
	}
	if events[0].Timestamp != 1 {
		t.Errorf("events[0].Timestamp = %d, want 1", events[0].Timestamp)
	}
	if events[2].Timestamp != 3 {
		t.Errorf("events[2].Timestamp = %d, want 3", events[2].Timestamp)
	}

	if rb.Len() != 0 {
		t.Errorf("Len after drain = %d, want 0", rb.Len())
	}
}

func TestRingBuffer_DrainPartial(t *testing.T) {
	rb := NewRingBuffer(256)
	for i := 0; i < 10; i++ {
		rb.Enqueue(makeEvent("s1", int64(i)))
	}

	events := rb.Drain(3)
	if len(events) != 3 {
		t.Fatalf("Drain returned %d events, want 3", len(events))
	}
	if rb.Len() != 7 {
		t.Errorf("Len = %d, want 7", rb.Len())
	}

	events = rb.Drain(100)
	if len(events) != 7 {
		t.Fatalf("Drain returned %d events, want 7", len(events))
	}
}

func TestRingBuffer_DrainEmpty(t *testing.T) {
	rb := NewRingBuffer(256)
	events := rb.Drain(10)
	if events != nil {
		t.Errorf("Drain on empty buffer returned %d events", len(events))
	}
}

func TestRingBuffer_Overflow(t *testing.T) {
	rb := NewRingBuffer(256) // minimum capacity
	// Fill the buffer.
	for i := 0; i < 256; i++ {
		rb.Enqueue(makeEvent("s1", int64(i)))
	}
	if rb.Dropped() != 0 {
		t.Errorf("Dropped = %d before overflow", rb.Dropped())
	}

	// Overflow: enqueue one more.
	rb.Enqueue(makeEvent("s1", 999))
	if rb.Dropped() != 1 {
		t.Errorf("Dropped = %d, want 1", rb.Dropped())
	}

	// The oldest event should have been dropped.
	events := rb.Drain(256)
	if len(events) != 256 {
		t.Fatalf("Drain returned %d events, want 256", len(events))
	}
	// Last event should be the overflow event.
	if events[len(events)-1].Timestamp != 999 {
		t.Errorf("last event timestamp = %d, want 999", events[len(events)-1].Timestamp)
	}
}

func TestRingBuffer_ConcurrentEnqueue(t *testing.T) {
	rb := NewRingBuffer(4096)
	var wg sync.WaitGroup
	numProducers := 8
	eventsPerProducer := 500

	for p := 0; p < numProducers; p++ {
		wg.Add(1)
		go func(pid int) {
			defer wg.Done()
			for i := 0; i < eventsPerProducer; i++ {
				rb.Enqueue(makeEvent("s1", int64(pid*1000+i)))
			}
		}(p)
	}
	wg.Wait()

	total := numProducers * eventsPerProducer
	drained := 0
	for {
		events := rb.Drain(1000)
		if len(events) == 0 {
			break
		}
		drained += len(events)
	}

	// All events should be accounted for (drained + dropped).
	if int64(drained)+rb.Dropped() != int64(total) {
		t.Errorf("drained=%d + dropped=%d != total=%d", drained, rb.Dropped(), total)
	}
}

func TestRingBuffer_MinCapacity(t *testing.T) {
	rb := NewRingBuffer(1) // should be clamped to 256
	if rb.Capacity() != 256 {
		t.Errorf("Capacity = %d, want 256", rb.Capacity())
	}
}

func TestRingBuffer_MaxCapacity(t *testing.T) {
	rb := NewRingBuffer(999999) // should be clamped to 65536
	if rb.Capacity() != 65536 {
		t.Errorf("Capacity = %d, want 65536", rb.Capacity())
	}
}
