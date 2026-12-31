// Package vault seals the secrets of a tool with envelope encryption.
//
// Secrets are sealed with AES-256-GCM under a data key that belongs to one
// workspace. Data keys are stored in the database, themselves sealed
// ("wrapped") by the master key. The master key never touches the disk: it comes
// from a variable of the environment, or from the file that a second one names,
// for what hands secrets over as files. Copying the database alone therefore
// reveals nothing, and replacing the master key only rewraps the data keys.
package vault

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

// Program is the tool that owns the secrets.
type Program struct {
	// Name is part of what is sealed, so what one tool sealed does not open in
	// another. It never changes: nothing sealed before would open any more.
	Name string
	// Env is the variable that carries the master key. The one that names a file
	// has _FILE at the end.
	Env string
}

// EnvFile is the variable that names the file with the master key.
func (p Program) EnvFile() string { return p.Env + "_FILE" }

// ErrNoMasterKey means that no master key was given.
var ErrNoMasterKey = errors.New("no master key")

// ErrWrongMasterKey means that the master key does not open the data keys.
var ErrWrongMasterKey = errors.New("wrong master key")

// keyError says with the names of the tool what one of the errors above means.
type keyError struct {
	text string
	is   error
}

func (e keyError) Error() string { return e.text }
func (e keyError) Unwrap() error { return e.is }

var errNoName = errors.New("vault: the program has no name")

// magic prefixes every sealed value, so the format can evolve and values
// sealed before envelope encryption are recognisable.
var magic = []byte("LFv2")

// DataKey is a workspace data key as stored: Wrapped is sealed by the master key.
type DataKey struct {
	ID          string
	WorkspaceID string
	Wrapped     []byte
	Active      bool
	CreatedAt   time.Time
}

// KeyStore persists data keys.
type KeyStore interface {
	ActiveDataKey(ctx context.Context, workspaceID string) (*DataKey, error) // nil, nil when none
	DataKey(ctx context.Context, id string) (*DataKey, error)
	CreateDataKey(ctx context.Context, k *DataKey) error
}

// Vault seals and opens secrets for a workspace.
type Vault struct {
	of    Program
	kek   cipher.AEAD
	store KeyStore

	mu   sync.Mutex
	keys map[string]cipher.AEAD // data key id -> cipher
}

// GenerateKey returns a new random master key, base64-encoded.
func GenerateKey() string {
	k := make([]byte, 32)
	if _, err := rand.Read(k); err != nil {
		panic(err)
	}
	return base64.StdEncoding.EncodeToString(k)
}

// MasterKey reads the master key from the environment.
func (p Program) MasterKey() ([]byte, error) {
	return p.ParseKey(os.Getenv(p.Env), os.Getenv(p.EnvFile()), p.Env)
}

// ParseKey decodes a base64 key given directly or in a file. from is what the
// errors call it.
func (p Program) ParseKey(value, file, from string) ([]byte, error) {
	if value == "" && file != "" {
		b, err := os.ReadFile(file)
		if err != nil {
			return nil, fmt.Errorf("read %s_FILE: %w", from, err)
		}
		value = string(b)
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, keyError{fmt.Sprintf("%s is not set: generate one with `%s local keygen` and export it before starting %[2]s", p.Env, p.Name), ErrNoMasterKey}
	}
	key, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		return nil, fmt.Errorf("%s is not valid base64: %w", from, err)
	}
	if len(key) != 32 {
		return nil, fmt.Errorf("%s must be 32 bytes, base64-encoded (use `%s local keygen`)", from, p.Name)
	}
	return key, nil
}

func newAEAD(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// New builds a vault over store with the given 32-byte master key.
func (p Program) New(masterKey []byte, store KeyStore) (*Vault, error) {
	if p.Name == "" {
		return nil, errNoName
	}
	if len(masterKey) != 32 {
		return nil, errors.New("master key must be 32 bytes")
	}
	kek, err := newAEAD(masterKey)
	if err != nil {
		return nil, err
	}
	return &Vault{of: p, kek: kek, store: store, keys: map[string]cipher.AEAD{}}, nil
}

// wrapAAD binds a wrapped data key to its id and workspace.
func (p Program) wrapAAD(id, ws string) []byte {
	return []byte(p.Name + "-dek\x00" + id + "\x00" + ws)
}

// Wrap seals a raw data key with the given master-key cipher.
func (p Program) Wrap(kek cipher.AEAD, id, ws string, raw []byte) ([]byte, error) {
	if p.Name == "" {
		return nil, errNoName
	}
	nonce := make([]byte, kek.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return kek.Seal(nonce, nonce, raw, p.wrapAAD(id, ws)), nil
}

// Unwrap opens a data key sealed by Wrap.
func (p Program) Unwrap(kek cipher.AEAD, k *DataKey) ([]byte, error) {
	ns := kek.NonceSize()
	if len(k.Wrapped) < ns {
		return nil, errors.New("wrapped key too short")
	}
	raw, err := kek.Open(nil, k.Wrapped[:ns], k.Wrapped[ns:], p.wrapAAD(k.ID, k.WorkspaceID))
	if err != nil {
		return nil, keyError{p.Env + " does not match the key this database was set up with", ErrWrongMasterKey}
	}
	return raw, nil
}

// MasterCipher returns an AEAD for a master key (used to rewrap keys).
func MasterCipher(masterKey []byte) (cipher.AEAD, error) { return newAEAD(masterKey) }

// Check verifies that the master key opens the given data key.
func (v *Vault) Check(k *DataKey) error {
	_, err := v.of.Unwrap(v.kek, k)
	return err
}

func (v *Vault) open(k *DataKey) (cipher.AEAD, error) {
	if a, ok := v.keys[k.ID]; ok {
		return a, nil
	}
	raw, err := v.of.Unwrap(v.kek, k)
	if err != nil {
		return nil, err
	}
	a, err := newAEAD(raw)
	if err != nil {
		return nil, err
	}
	v.keys[k.ID] = a
	return a, nil
}

// activeKey returns the workspace's current data key, creating it on first use.
func (v *Vault) activeKey(ctx context.Context, ws string) (string, cipher.AEAD, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	k, err := v.store.ActiveDataKey(ctx, ws)
	if err != nil {
		return "", nil, err
	}
	if k == nil {
		raw := make([]byte, 32)
		if _, err := rand.Read(raw); err != nil {
			return "", nil, err
		}
		k = &DataKey{ID: newKeyID(), WorkspaceID: ws, Active: true, CreatedAt: time.Now().UTC()}
		if k.Wrapped, err = v.of.Wrap(v.kek, k.ID, ws, raw); err != nil {
			return "", nil, err
		}
		if err := v.store.CreateDataKey(ctx, k); err != nil {
			return "", nil, err
		}
	}
	a, err := v.open(k)
	return k.ID, a, err
}

func newKeyID() string {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return "dk_" + strings.TrimRight(base64.RawURLEncoding.EncodeToString(b), "=")
}

// valueAAD binds a sealed value to its workspace, so it cannot be moved to another one.
func (p Program) valueAAD(ws string) []byte { return []byte(p.Name + "-secret\x00" + ws) }

// Encrypt seals plain for workspace ws.
// Format: magic | len(keyID) | keyID | nonce | ciphertext.
func (v *Vault) Encrypt(ctx context.Context, ws string, plain []byte) ([]byte, error) {
	id, a, err := v.activeKey(ctx, ws)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, a.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	out := append([]byte{}, magic...)
	out = append(out, byte(len(id)))
	out = append(out, id...)
	out = append(out, nonce...)
	return a.Seal(out, nonce, plain, v.of.valueAAD(ws)), nil
}

// IsSealed reports whether data uses the envelope format.
func IsSealed(data []byte) bool { return bytes.HasPrefix(data, magic) }

// Decrypt opens data sealed by Encrypt for workspace ws.
func (v *Vault) Decrypt(ctx context.Context, ws string, data []byte) ([]byte, error) {
	if !IsSealed(data) || len(data) < len(magic)+1 {
		return nil, errors.New("secret is not in the vault format")
	}
	rest := data[len(magic):]
	n := int(rest[0])
	if len(rest) < 1+n {
		return nil, errors.New("secret is truncated")
	}
	id := string(rest[1 : 1+n])
	rest = rest[1+n:]

	v.mu.Lock()
	a, ok := v.keys[id]
	v.mu.Unlock()
	if !ok {
		k, err := v.store.DataKey(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("data key %s: %w", id, err)
		}
		if k.WorkspaceID != ws {
			return nil, errors.New("secret belongs to another workspace")
		}
		v.mu.Lock()
		a, err = v.open(k)
		v.mu.Unlock()
		if err != nil {
			return nil, err
		}
	}
	ns := a.NonceSize()
	if len(rest) < ns {
		return nil, errors.New("secret is truncated")
	}
	return a.Open(nil, rest[:ns], rest[ns:], v.of.valueAAD(ws))
}

// EncryptJSON marshals and seals a value.
func (v *Vault) EncryptJSON(ctx context.Context, ws string, val any) ([]byte, error) {
	b, err := json.Marshal(val)
	if err != nil {
		return nil, err
	}
	return v.Encrypt(ctx, ws, b)
}

// DecryptJSON opens and unmarshals into out.
func (v *Vault) DecryptJSON(ctx context.Context, ws string, data []byte, out any) error {
	b, err := v.Decrypt(ctx, ws, data)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}

// MemoryKeys is an in-memory KeyStore for tests.
type MemoryKeys struct {
	mu   sync.Mutex
	keys map[string]*DataKey
}

func (m *MemoryKeys) ActiveDataKey(_ context.Context, ws string) (*DataKey, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, k := range m.keys {
		if k.WorkspaceID == ws && k.Active {
			return k, nil
		}
	}
	return nil, nil
}

func (m *MemoryKeys) DataKey(_ context.Context, id string) (*DataKey, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if k, ok := m.keys[id]; ok {
		return k, nil
	}
	return nil, errors.New("not found")
}

func (m *MemoryKeys) CreateDataKey(_ context.Context, k *DataKey) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.keys == nil {
		m.keys = map[string]*DataKey{}
	}
	m.keys[k.ID] = k
	return nil
}

// Temporary returns a vault with a random master key and the data keys in
// memory, for tests.
func (p Program) Temporary() *Vault {
	k, _ := base64.StdEncoding.DecodeString(GenerateKey())
	v, _ := p.New(k, &MemoryKeys{})
	return v
}
