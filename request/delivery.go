package request

import (
	"encoding/hex"
	"sync"
)

// DeliveryHistory stores hashes of session, revision and nonce. Unconfirmed
// writes use a session-scoped message fingerprint in the revision slot.
// A reservation survives an ambiguous acknowledgement and a replaced link.
type DeliveryHistory interface {
	LoadDeliveries() ([][3]string, error)
	SaveDeliveries([][3]string) error
}

type deliveryLog struct {
	mu      sync.Mutex
	history DeliveryHistory
	recent  [][3]string
	failed  bool
}

const retainedDeliveries = 4096

// RestoreDeliveries runs once, before the server starts accepting requests.
func (s *Store) RestoreDeliveries(history DeliveryHistory) error {
	records, err := history.LoadDeliveries()
	if len(records) > retainedDeliveries {
		err = ErrInvalid
	}
	for _, row := range records {
		for _, id := range row {
			if _, decodeErr := hex.DecodeString(id); len(id) != 64 || decodeErr != nil {
				err = ErrInvalid
			}
		}
	}
	s.delivery.history = history
	s.delivery.recent = records
	s.delivery.failed = err != nil
	return err
}

// Serialize only the reservation. Network I/O is outside this critical section.
func (s *Store) reserveDelivery(source, session, revision, nonce, text string) error {
	log := &s.delivery
	log.mu.Lock()
	defer log.mu.Unlock()
	if log.failed || s.HasSession(source, session) {
		return ErrUnavailable
	}
	record := [3]string{ID(source, session), ID(revision), ID(nonce)}
	uncertain := ID("unconfirmed", record[0], revision, text)
	latest := true
	for i := len(log.recent) - 1; i >= 0; i-- {
		old := log.recent[i]
		if old[0] != record[0] {
			continue
		}
		if old[2] == record[2] || old[1] == uncertain || (latest && old[1] == record[1]) {
			return ErrUnavailable
		}
		latest = false
	}
	next := append(log.recent, record)
	if len(next) > retainedDeliveries {
		next = next[1:]
	}
	if log.history != nil {
		if err := log.history.SaveDeliveries(next); err != nil {
			return ErrUnavailable
		}
	}
	log.recent = next
	return nil
}

// An ambiguous write must not be replayed. Narrow the revision reservation
// to this message while retaining the original nonce across reconnects.
// Keep the stricter reservation if persistence fails or the process exits.
func (s *Store) markUnconfirmed(source, session, revision, nonce, text string) {
	log := &s.delivery
	log.mu.Lock()
	defer log.mu.Unlock()
	record := [3]string{ID(source, session), ID(revision), ID(nonce)}
	for i := len(log.recent) - 1; i >= 0; i-- {
		if log.recent[i] != record {
			continue
		}
		log.recent[i][1] = ID("unconfirmed", record[0], revision, text)
		if log.history != nil && log.history.SaveDeliveries(log.recent) != nil {
			log.recent[i] = record
		}
		return
	}
}

// ReserveTerminal records only a client attempt identifier, never terminal text.
func (s *Store) ReserveTerminal(session, nonce string) error {
	if len(nonce) != 32 {
		return ErrInvalid
	}
	raw, err := hex.DecodeString(nonce)
	if err != nil {
		return ErrInvalid
	}
	key := hex.EncodeToString(raw)
	return s.reserveDelivery("terminal", session, key, key, "")
}
