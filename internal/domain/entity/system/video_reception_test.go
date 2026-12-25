package system

import (
	"testing"
	"time"
)

func TestReceptionValidation(t *testing.T) {
	now := time.Now()
	sample := ReceptionSample{SessionID: 2, CameraID: 5, Profile: "main", Received: 98, Lost: 2, ObservedAt: now, DurationMS: 4000}
	if !sample.ValidAt(now) || !sample.LossWindow() {
		t.Fatal(sample)
	}
	for _, change := range []func(*ReceptionSample){
		func(s *ReceptionSample) { s.Profile = "auto" }, func(s *ReceptionSample) { s.Lost = 1 }, func(s *ReceptionSample) { s.Lost = ^uint32(0) },
		func(s *ReceptionSample) { s.ObservedAt = now.Add(-46 * time.Second) }, func(s *ReceptionSample) { s.ObservedAt = now.Add(6 * time.Second) },
		func(s *ReceptionSample) { s.DurationMS = 3999 }, func(s *ReceptionSample) { s.DurationMS = 20001 }, func(s *ReceptionSample) { s.SessionID = 0 }, func(s *ReceptionSample) { s.CameraID = 0 },
	} {
		s := sample
		change(&s)
		if s.ValidAt(now) {
			t.Fatal("accepted invalid sample", s)
		}
	}
}

func TestReceptionStreaks(t *testing.T) {
	var s ReceptionState
	start := time.Now()
	for _, step := range []struct {
		sec                     int
		profile                 string
		lost                    uint32
		accepted, open, resolve bool
	}{
		{0, "main", 4, true, false, false},
		{0, "main", 4, false, false, false},
		{2, "main", 4, false, false, false},
		{5, "sub", 4, true, false, false},
		{36, "sub", 4, true, false, false},
		{41, "sub", 4, true, true, false},
		{46, "sub", 6, true, false, false},
		{51, "sub", 1, true, false, false},
		{56, "sub", 2, true, false, false},
		{61, "sub", 1, true, false, false},
		{66, "sub", 1, true, false, false},
		{99, "sub", 1, true, false, false},
		{104, "sub", 1, true, false, false},
		{109, "sub", 1, true, false, true},
		{114, "sub", 1, true, false, false},
	} {
		a, o, r := s.Observe(ReceptionSample{ObservedAt: start.Add(time.Duration(step.sec) * time.Second), Profile: step.profile, Received: 200 - step.lost, Lost: step.lost, DurationMS: 5000})
		if a != step.accepted || o != step.open || r != step.resolve {
			t.Fatalf("step %+v got %v %v %v state %+v", step, a, o, r, s)
		}
	}
}

func TestReceptionRechecksCameraOnNewLossStreak(t *testing.T) {
	for _, tc := range []struct {
		name, profile string
		gap           time.Duration
	}{
		{"after viewer silence", "sub", 50 * time.Second},
		{"after profile change", "main", 5 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			at := time.Unix(1000, 0)
			s := ReceptionState{ObservedAt: at, Profile: "sub", Losses: 2, Degraded: true}
			at = at.Add(tc.gap)
			for _, step := range []struct {
				sec                          int
				lost                         uint32
				accepted, checkOpen, recover bool
			}{
				{0, 6, true, false, false},
				{0, 6, false, false, false},
				{5, 6, true, true, false},
				{5, 6, false, false, false},
				{10, 6, true, false, false},
				{15, 0, true, false, false},
				{20, 0, true, false, false},
				{25, 0, true, false, true},
			} {
				sample := ReceptionSample{ObservedAt: at.Add(time.Duration(step.sec) * time.Second), Profile: tc.profile, Received: 200 - step.lost, Lost: step.lost, DurationMS: 5000}
				accepted, checkOpen, recovered := s.Observe(sample)
				if accepted != step.accepted || checkOpen != step.checkOpen || recovered != step.recover || s.Degraded == step.recover {
					t.Fatalf("step %+v got accepted=%t checkOpen=%t recovered=%t state=%+v", step, accepted, checkOpen, recovered, s)
				}
			}
		})
	}
}
