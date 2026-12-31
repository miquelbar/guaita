package config

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// RemoteSession stores the verifier and original deadline for the single paired device.
type RemoteSession struct {
	Verifier string    `json:"verifier,omitempty"`
	Expires  time.Time `json:"expires,omitempty"`
}

// ProfileStore serializes ownership of private runtime state across server processes.
type ProfileStore struct {
	path string
	lock *os.File
}

// OpenProfileStore opens the private runtime state for a configuration profile.
func OpenProfileStore(configPath string) (*ProfileStore, error) {
	if configPath == "" {
		return nil, nil
	}
	if err := os.MkdirAll(filepath.Dir(configPath), 0o700); err != nil {
		return nil, err
	}
	path := configPath + ".session"
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0o600)
	if err != nil {
		return nil, err
	}
	info, err := lock.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 {
		_ = lock.Close()
		return nil, errors.New("invalid pairing lock file")
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = lock.Close()
		return nil, err
	}
	return &ProfileStore{path: configPath, lock: lock}, nil
}

func (s *ProfileStore) Close() error {
	if s == nil {
		return nil
	}
	return s.lock.Close()
}

func (s *ProfileStore) LoadSession() (RemoteSession, error) {
	var session RemoteSession
	if s == nil {
		return session, nil
	}
	if err := readPrivateJSON(s.path+".session", 1024, &session); err != nil {
		return RemoteSession{}, err
	}
	if session.Verifier != "" {
		digest, err := hex.DecodeString(session.Verifier)
		if err != nil || len(digest) != sha256.Size || session.Expires.IsZero() {
			return RemoteSession{}, errors.New("invalid pairing credential verifier")
		}
	}
	return session, nil
}

func (s *ProfileStore) SaveSession(session RemoteSession) error {
	if s == nil {
		return nil
	}
	return writePrivateJSON(s.path+".session", session)
}

// TLSIdentity stores the generated certificate and key for direct HTTPS.
type TLSIdentity struct {
	Certificate []byte `json:"certificate"`
	PrivateKey  []byte `json:"private_key"`
}

func (s *ProfileStore) LoadTLS() (TLSIdentity, error) {
	var identity TLSIdentity
	if s != nil {
		if err := readPrivateJSON(s.path+".tls", 16384, &identity); err != nil {
			return TLSIdentity{}, err
		}
	}
	return identity, nil
}

func (s *ProfileStore) SaveTLS(identity TLSIdentity) error {
	if s == nil {
		return nil
	}
	return writePrivateJSON(s.path+".tls", identity)
}

func readPrivateJSON(path string, limit int64, value any) error {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 || info.Size() > limit {
		return errors.New("invalid private runtime state file")
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return err
	}
	if int64(len(data)) > limit {
		return errors.New("private runtime state exceeds the size limit")
	}
	return json.Unmarshal(data, value)
}

// LoadHistoryLinks reads optional, explicitly provisioned read-only links.
// The file contains terminal digests and thread IDs, never message bodies.
func (s *ProfileStore) LoadHistoryLinks() (map[string]string, error) {
	if s == nil {
		return nil, nil
	}
	var links map[string]string
	if err := readPrivateJSON(s.path+".history", 64<<10, &links); err != nil {
		return nil, err
	}
	seen := make(map[string]bool)
	for key, id := range links {
		digest, err := hex.DecodeString(key)
		if err != nil || len(digest) != 16 || id == "" || seen[id] {
			return nil, errors.New("invalid or ambiguous history link")
		}
		seen[id] = true
	}
	return links, nil
}

// LoadDeliveries restores the bounded, content-free send reservation log.
func (s *ProfileStore) LoadDeliveries() ([][3]string, error) {
	var rows [][3]string
	if s == nil {
		return nil, nil
	}
	err := readPrivateJSON(s.path+".deliveries", 2<<20, &rows)
	return rows, err
}

func (s *ProfileStore) SaveDeliveries(rows [][3]string) error {
	if s == nil {
		return nil
	}
	return writePrivateJSON(s.path+".deliveries", rows)
}
