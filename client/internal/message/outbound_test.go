package message

import (
	"errors"
	"testing"
)

func TestOutboundMessageDeliveryPath(t *testing.T) {
	message := NewOutbound("hello")

	for _, next := range []State{StateSubmitted, StateWaitingAcknowledgement, StateDelivered} {
		if err := message.Transition(next); err != nil {
			t.Fatalf("Transition(%s) error = %v", next, err)
		}
	}

	if message.State != StateDelivered {
		t.Fatalf("state = %s, want %s", message.State, StateDelivered)
	}
	if message.Attempts != 1 {
		t.Fatalf("attempts = %d, want 1", message.Attempts)
	}
}

func TestOutboundMessageRetryReturnsToPending(t *testing.T) {
	message := NewOutbound("hello")
	transitions := []State{
		StateSubmitted,
		StateWaitingAcknowledgement,
		StatePending,
		StateSubmitted,
	}
	for _, next := range transitions {
		if err := message.Transition(next); err != nil {
			t.Fatalf("Transition(%s) error = %v", next, err)
		}
	}

	if message.Attempts != 2 {
		t.Fatalf("attempts = %d, want 2", message.Attempts)
	}
}

func TestOutboundMessageRejectsInvalidTransition(t *testing.T) {
	message := NewOutbound("hello")

	err := message.Transition(StateDelivered)
	if !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("Transition(delivered) error = %v, want ErrInvalidTransition", err)
	}
	if message.State != StatePending {
		t.Fatalf("state changed to %s after rejected transition", message.State)
	}
}

func TestTerminalStateRejectsFurtherTransitions(t *testing.T) {
	message := NewOutbound("hello")
	if err := message.Transition(StateExpired); err != nil {
		t.Fatalf("Transition(expired) error = %v", err)
	}

	err := message.Transition(StatePending)
	if !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("Transition(pending) error = %v, want ErrInvalidTransition", err)
	}
}
