package notify

import (
	"log"
	"sync"
)

type waitingState uint8

const (
	waitingPending waitingState = iota + 1
	waitingResolving
	waitingResolved
)

// ClaimResult describes whether an action acquired a pending approval request.
type ClaimResult uint8

const (
	ClaimMissing ClaimResult = iota
	ClaimAcquired
	ClaimConsumed
)

// Claim identifies one attempt, even if a pane or prompt ID is reused.
type Claim struct {
	Result ClaimResult
	pane   string
	ticket uint64
}

// NotificationOption represents an interactive choice on actionable notifications.
type NotificationOption struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Style string `json:"style,omitempty"`
}

// NotificationEvent holds details for an agent approval request.
type NotificationEvent struct {
	Title            string
	Body             string
	PaneID           string
	PromptKey        string
	PairingURL       string
	ActionApproveURL string
	ActionRejectURL  string
	Options          []NotificationOption
	ReviewOnly       bool
}

// Notifier defines the common interface for notification channels.
type Notifier interface {
	Name() string
	Notify(event NotificationEvent) error
}

// ResolutionNotifier updates a previously delivered notification after an action wins the request.
type ResolutionNotifier interface {
	Resolve(paneID, promptKey, action string) error
}

// PendingNotifier resets channel-local state before a new request is delivered.
type PendingNotifier interface {
	BeginPending(paneID, promptKey string)
}

// Dispatcher coordinates multi-channel delivery with per-pane state transition deduplication.
type Dispatcher struct {
	mu              sync.Mutex
	notifiers       []Notifier
	waitingByPane   map[string]waitingState
	promptKeyByPane map[string]string
	deliveredByPane map[string]map[string]bool
	inFlightByPane  map[string]map[string]uint64
	deliverySeq     uint64
	claims          map[string]uint64
}

// NewDispatcher creates an empty notification dispatcher.
func NewDispatcher() *Dispatcher {
	return &Dispatcher{
		claims:          make(map[string]uint64),
		notifiers:       make([]Notifier, 0),
		waitingByPane:   make(map[string]waitingState),
		promptKeyByPane: make(map[string]string),
		deliveredByPane: make(map[string]map[string]bool),
		inFlightByPane:  make(map[string]map[string]uint64),
	}
}

// Register adds a notifier channel to the dispatcher.
func (d *Dispatcher) Register(n Notifier) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.notifiers = append(d.notifiers, n)
}

// RegisterOrReplace adds a notifier or replaces an existing one with the same name.
func (d *Dispatcher) RegisterOrReplace(n Notifier) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for k := range d.deliveredByPane {
		delete(d.deliveredByPane[k], n.Name())
		delete(d.inFlightByPane[k], n.Name())
	}
	for i, existing := range d.notifiers {
		if existing.Name() == n.Name() {
			d.notifiers[i] = n
			return
		}
	}
	d.notifiers = append(d.notifiers, n)
}

// Unregister removes any notifier matching the given name.
func (d *Dispatcher) Unregister(name string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	filtered := d.notifiers[:0]
	for _, existing := range d.notifiers {
		if existing.Name() != name {
			filtered = append(filtered, existing)
		}
	}
	d.notifiers = filtered
}

func (d *Dispatcher) resetPaneDeliveryLocked(key, promptKey string) {
	d.promptKeyByPane[key] = promptKey
	d.deliveredByPane[key] = make(map[string]bool, len(d.notifiers))
	d.inFlightByPane[key] = make(map[string]uint64, len(d.notifiers))
}

func (d *Dispatcher) deletePaneStateLocked(key string) {
	delete(d.claims, key)
	delete(d.waitingByPane, key)
	delete(d.promptKeyByPane, key)
	delete(d.deliveredByPane, key)
	delete(d.inFlightByPane, key)
}

func (d *Dispatcher) deliverMissingLocked(key string, event NotificationEvent) {
	if d.deliveredByPane[key] == nil {
		d.deliveredByPane[key] = make(map[string]bool, len(d.notifiers))
	}
	if d.inFlightByPane[key] == nil {
		d.inFlightByPane[key] = make(map[string]uint64, len(d.notifiers))
	}

	for _, n := range d.notifiers {
		chName := n.Name()
		if d.deliveredByPane[key][chName] || d.inFlightByPane[key][chName] != 0 {
			continue
		}
		d.deliverySeq++
		ticket := d.deliverySeq
		d.inFlightByPane[key][chName] = ticket
		go func(target Notifier, name string) {
			err := target.Notify(event)
			if err != nil {
				log.Printf("[%s] notification delivery failed: %v", name, err)
			}
			d.mu.Lock()
			defer d.mu.Unlock()
			if d.inFlightByPane[key][name] == ticket {
				delete(d.inFlightByPane[key], name)
				if err == nil && d.deliveredByPane[key] != nil {
					d.deliveredByPane[key][name] = true
				}
			}
		}(n, chName)
	}
}

func (d *Dispatcher) beginPending(event NotificationEvent) {
	for _, notifier := range d.notifiers {
		if pending, ok := notifier.(PendingNotifier); ok {
			pending.BeginPending(event.PaneID, event.PromptKey)
		}
	}
}

// DispatchOnWaiting dispatches notifications only on transition from non-waiting to waiting for a pane.
func (d *Dispatcher) DispatchOnWaiting(isWaiting bool, event NotificationEvent) {
	d.mu.Lock()
	defer d.mu.Unlock()

	key := event.PaneID
	if key == "" {
		key = "_default"
	}

	if isWaiting {
		if d.waitingByPane[key] == 0 {
			d.waitingByPane[key] = waitingPending
			d.resetPaneDeliveryLocked(key, event.PromptKey)
			d.beginPending(event)
			d.deliverMissingLocked(key, event)
		} else if d.waitingByPane[key] == waitingPending {
			if event.PromptKey != "" && d.promptKeyByPane[key] != "" && event.PromptKey != d.promptKeyByPane[key] {
				d.resetPaneDeliveryLocked(key, event.PromptKey)
				d.beginPending(event)
			}
			d.deliverMissingLocked(key, event)
		}
	} else {
		if key == "_default" {
			clear(d.claims)
			d.waitingByPane = make(map[string]waitingState)
			d.promptKeyByPane = make(map[string]string)
			d.deliveredByPane = make(map[string]map[string]bool)
			d.inFlightByPane = make(map[string]map[string]uint64)
		} else {
			d.deletePaneStateLocked(key)
		}
	}
}

// SyncWaitingPanes updates waiting state across all active panes simultaneously,
// firing independent notifications for every newly blocked pane and clearing resolved ones.
func (d *Dispatcher) SyncWaitingPanes(events []NotificationEvent) {
	d.mu.Lock()
	defer d.mu.Unlock()

	activeKeys := make(map[string]bool, len(events))
	for _, ev := range events {
		key := ev.PaneID
		if key == "" {
			key = "_default"
		}
		activeKeys[key] = true
		if d.waitingByPane[key] == 0 {
			d.waitingByPane[key] = waitingPending
			d.resetPaneDeliveryLocked(key, ev.PromptKey)
			d.beginPending(ev)
			d.deliverMissingLocked(key, ev)
		} else {
			if ev.PromptKey != "" && ev.PromptKey != d.promptKeyByPane[key] {
				// A successor can appear while the previous write awaits confirmation.
				delete(d.claims, key)
				d.waitingByPane[key] = waitingPending
				d.resetPaneDeliveryLocked(key, ev.PromptKey)
				d.beginPending(ev)
			}
			if d.waitingByPane[key] == waitingPending {
				d.deliverMissingLocked(key, ev)
			}
		}
	}
	for k, st := range d.waitingByPane {
		if !activeKeys[k] {
			if st == waitingPending || st == waitingResolving {
				for _, notifier := range d.notifiers {
					if resolver, ok := notifier.(ResolutionNotifier); ok {
						go func(res ResolutionNotifier, pane, promptKey string) {
							_ = res.Resolve(pane, promptKey, "completed")
						}(resolver, k, d.promptKeyByPane[k])
					}
				}
			}
			d.deletePaneStateLocked(k)
		}
	}
}

func paneKey(paneID string) string {
	if paneID == "" {
		return "_default"
	}
	return paneID
}

// ClaimWaiting atomically acquires a pending request so only one control channel can answer it.
func (d *Dispatcher) ClaimWaiting(paneID string) Claim {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.claimWaitingLocked(paneKey(paneID))
}

// ClaimPrompt acquires a pending notification only if it still identifies the current prompt.
func (d *Dispatcher) ClaimPrompt(paneID, promptKey string) Claim {
	d.mu.Lock()
	defer d.mu.Unlock()
	if paneID == "" || promptKey == "" || d.promptKeyByPane[paneID] != promptKey {
		return Claim{Result: ClaimMissing}
	}
	return d.claimWaitingLocked(paneID)
}

func (d *Dispatcher) claimWaitingLocked(key string) Claim {
	switch d.waitingByPane[key] {
	case waitingPending:
		d.waitingByPane[key] = waitingResolving
		d.deliverySeq++
		d.claims[key] = d.deliverySeq
		return Claim{Result: ClaimAcquired, pane: key, ticket: d.deliverySeq}
	case waitingResolving, waitingResolved:
		return Claim{Result: ClaimConsumed}
	default:
		return Claim{Result: ClaimMissing}
	}
}

// FinishWaiting commits a successful action or releases the request after a delivery failure.
func (d *Dispatcher) FinishWaiting(claim Claim, action string, success bool) {
	d.mu.Lock()
	key := claim.pane
	if claim.ticket == 0 || d.claims[key] != claim.ticket || d.waitingByPane[key] != waitingResolving {
		d.mu.Unlock()
		return
	}
	delete(d.claims, key)
	if !success {
		d.waitingByPane[key] = waitingPending
		d.mu.Unlock()
		return
	}
	d.waitingByPane[key] = waitingResolved
	promptKey := d.promptKeyByPane[key]
	resolvers := make([]ResolutionNotifier, 0, len(d.notifiers))
	for _, notifier := range d.notifiers {
		if resolver, ok := notifier.(ResolutionNotifier); ok {
			resolvers = append(resolvers, resolver)
		}
	}
	d.mu.Unlock()

	for _, resolver := range resolvers {
		go func(target ResolutionNotifier) {
			if err := target.Resolve(key, promptKey, action); err != nil {
				log.Printf("notification resolution update failed: %v", err)
			}
		}(resolver)
	}
}

// IsWaitingConsumed reports whether an active request is resolving or already resolved.
func (d *Dispatcher) IsWaitingConsumed(paneID string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	state := d.waitingByPane[paneKey(paneID)]
	return state == waitingResolving || state == waitingResolved
}

// ChannelCount returns the number of active notification channels.
func (d *Dispatcher) ChannelCount() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.notifiers)
}
