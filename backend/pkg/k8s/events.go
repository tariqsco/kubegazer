/*
 * File: backend/pkg/k8s/events.go
 * Author: Tariq Scott
 * Description: Maps corev1.Event resources to EventSummary DTOs. Events
 *              are the cluster's own narration of what went wrong:
 *              FailedScheduling, BackOff, Unhealthy, Killing.
 */

package k8s

import (
	"sort"
	"time"

	corev1 "k8s.io/api/core/v1"
)

type EventSummary struct {
	Namespace    string    `json:"namespace"`
	Type         string    `json:"type"` // Normal or Warning
	Reason       string    `json:"reason"`
	Message      string    `json:"message"`
	InvolvedKind string    `json:"involvedKind"`
	InvolvedName string    `json:"involvedName"`
	Count        int32     `json:"count"`
	FirstSeen    time.Time `json:"firstSeen"`
	LastSeen     time.Time `json:"lastSeen"`
}

func toEventSummary(event corev1.Event) EventSummary {
	lastSeen := event.LastTimestamp.Time
	if lastSeen.IsZero() {
		lastSeen = event.EventTime.Time
	}
	firstSeen := event.FirstTimestamp.Time
	if firstSeen.IsZero() {
		firstSeen = lastSeen
	}
	return EventSummary{
		Namespace:    event.Namespace,
		Type:         event.Type,
		Reason:       event.Reason,
		Message:      event.Message,
		InvolvedKind: event.InvolvedObject.Kind,
		InvolvedName: event.InvolvedObject.Name,
		Count:        event.Count,
		FirstSeen:    firstSeen,
		LastSeen:     lastSeen,
	}
}

// sortEvents orders most recent first, the way kubectl get events
// --sort-by=.lastTimestamp reads.
func sortEvents(events []EventSummary) {
	sort.Slice(events, func(i, j int) bool {
		return events[i].LastSeen.After(events[j].LastSeen)
	})
}
