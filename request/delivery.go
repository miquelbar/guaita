package request

import (
	"encoding/hex"
	"sync"
)

// DeliveryHistory stores only hashed session, revision and nonce identifiers.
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
func (s *Store) reserveDelivery(source, session, revision, nonce string) error {
	log := &s.delivery
	log.mu.Lock()
	defer log.mu.Unlock()
	if log.failed || s.HasSession(source, session) {
		return ErrUnavailable
	}
	record := [3]string{ID(source, session), ID(revision), ID(nonce)}
	latest := true
	for i := len(log.recent) - 1; i >= 0; i-- {
		old := log.recent[i]
		if old[0] != record[0] {
			continue
		}
		if old[2] == record[2] || (latest && old[1] == record[1]) {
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
