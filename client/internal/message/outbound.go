package message

import (
	"errors"
	"fmt"
)

var ErrInvalidTransition = errors.New("invalid message-state transition")

type State uint8

const (
	StatePending State = iota + 1
	StateSubmitted
	StateWaitingAcknowledgement
	StateDelivered
	StateFailed
	StateExpired
)

func (s State) String() string {
	switch s {
	case StatePending:
		return "pending"
	case StateSubmitted:
		return "submitted"
	case StateWaitingAcknowledgement:
		return "waiting for acknowledgement"
	case StateDelivered:
		return "delivered"
	case StateFailed:
		return "failed"
	case StateExpired:
		return "expired"
	default:
		return fmt.Sprintf("unknown state %d", s)
	}
}

type Outbound struct {
	Body     string
	State    State
	Attempts uint16
}

func NewOutbound(body string) *Outbound {
	return &Outbound{Body: body, State: StatePending}
}

func (m *Outbound) Transition(next State) error {
	if !canTransition(m.State, next) {
		return fmt.Errorf("%w: %s to %s", ErrInvalidTransition, m.State, next)
	}
	if next == StateSubmitted {
		m.Attempts++
	}
	m.State = next
	return nil
}

func canTransition(current, next State) bool {
	switch current {
	case StatePending:
		return next == StateSubmitted || next == StateExpired
	case StateSubmitted:
		return next == StateWaitingAcknowledgement || next == StatePending || next == StateFailed || next == StateExpired
	case StateWaitingAcknowledgement:
		return next == StateDelivered || next == StatePending || next == StateFailed || next == StateExpired
	case StateFailed:
		return next == StatePending || next == StateExpired
	case StateDelivered, StateExpired:
		return false
	default:
		return false
	}
}
