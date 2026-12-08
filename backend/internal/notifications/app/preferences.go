package app

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

// ErrRequired is an attempt to switch off a notice that must always go out.
var ErrRequired = errors.New("notifications: this notification can't be turned off")

// ErrUnknownPreference is an event or channel that doesn't exist here.
var ErrUnknownPreference = errors.New("notifications: unknown event or channel")

// EventPref is one row of the preferences screen.
type EventPref struct {
	Event    string          `json:"event"`
	Label    string          `json:"label"`
	Required bool            `json:"required"`
	Channels map[string]bool `json:"channels"`
}

// PreferencesView lists the channels this deployment can deliver and,
// for each event, whether each channel is on.
type PreferencesView struct {
	Channels []string    `json:"channels"`
	Events   []EventPref `json:"events"`
}

// events in screen order, with their labels.
var events = []struct{ event, label string }{
	{EventSalaryReceived, "Salary received"},
	{EventSplitSummary, "Split summary"},
	{EventTransferReceipt, "Transfer receipts"},
	{EventMonthlySummary, "Monthly summary"},
	{EventVerificationResult, "Verification results (always on)"},
	{EventTransferFailed, "Failed transfers (always on)"},
}

// channels this deployment can deliver: email always.
func (s *Service) channels() []string {
	out := []string{ChannelEmail}
	if s.Channels.Push {
		out = append(out, ChannelPush)
	}
	if s.Channels.SMS {
		out = append(out, ChannelSMS)
	}
	return out
}

func (s *Service) Preferences(ctx context.Context, userID uuid.UUID) (PreferencesView, error) {
	saved, err := s.Store.Preferences(ctx, userID)
	if err != nil {
		return PreferencesView{}, err
	}
	view := PreferencesView{Channels: s.channels(), Events: make([]EventPref, 0, len(events))}
	for _, e := range events {
		p := EventPref{Event: e.event, Label: e.label, Required: Required[e.event], Channels: map[string]bool{}}
		for _, ch := range view.Channels {
			on, set := saved[e.event][ch]
			p.Channels[ch] = p.Required || !set || on
		}
		view.Events = append(view.Events, p)
	}
	return view, nil
}

// SetPreference switches one notice on one channel. It only ever changes
// which notices go out; nothing about money.
func (s *Service) SetPreference(ctx context.Context, userID uuid.UUID, event, channel string, enabled bool) (PreferencesView, error) {
	known := false
	for _, e := range events {
		known = known || e.event == event
	}
	available := false
	for _, ch := range s.channels() {
		available = available || ch == channel
	}
	if !known || !available {
		return PreferencesView{}, ErrUnknownPreference
	}
	if Required[event] {
		return PreferencesView{}, ErrRequired
	}
	if err := s.Store.SetPreference(ctx, userID, event, channel, enabled, s.Now()); err != nil {
		return PreferencesView{}, err
	}
	return s.Preferences(ctx, userID)
}
