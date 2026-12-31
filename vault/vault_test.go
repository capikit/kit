package vault

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var shop = Program{Name: "shop", Env: "SHOP_MASTER_KEY"}

func key(t *testing.T) []byte {
	t.Helper()
	k, err := base64.StdEncoding.DecodeString(GenerateKey())
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestEnvelopeRoundTripAndIsolation(t *testing.T) {
	ctx := context.Background()
	keys := &MemoryKeys{}
	master := key(t)
	v, _ := shop.New(master, keys)

	a, err := v.Encrypt(ctx, "ws-a", []byte("token-a"))
	if err != nil {
		t.Fatal(err)
	}
	if !IsSealed(a) {
		t.Fatal("value is not in the envelope format")
	}
	got, err := v.Decrypt(ctx, "ws-a", a)
	if err != nil || string(got) != "token-a" {
		t.Fatalf("round trip: %q %v", got, err)
	}
	if _, err := v.Decrypt(ctx, "ws-b", a); err == nil {
		t.Fatal("a secret of workspace A opened as workspace B")
	}
	b, _ := v.Encrypt(ctx, "ws-b", []byte("token-b"))
	ka, _ := keys.ActiveDataKey(ctx, "ws-a")
	kb, _ := keys.ActiveDataKey(ctx, "ws-b")
	if ka == nil || kb == nil || ka.ID == kb.ID {
		t.Fatal("each workspace must get its own data key")
	}

	// A fresh vault (new process) with the same master key opens both.
	v2, _ := shop.New(master, keys)
	if got, err := v2.Decrypt(ctx, "ws-b", b); err != nil || string(got) != "token-b" {
		t.Fatalf("reopen: %q %v", got, err)
	}

	// The wrong master key is refused clearly.
	v3, _ := shop.New(key(t), keys)
	if err := v3.Check(ka); !errors.Is(err, ErrWrongMasterKey) {
		t.Fatalf("wrong master key: %v", err)
	}
}

func TestRewrapKeepsSecretsReadable(t *testing.T) {
	ctx := context.Background()
	keys := &MemoryKeys{}
	oldKey, newKey := key(t), key(t)
	v, _ := shop.New(oldKey, keys)
	sealed, _ := v.Encrypt(ctx, "ws", []byte("secret"))

	oldC, _ := MasterCipher(oldKey)
	newC, _ := MasterCipher(newKey)
	k, _ := keys.ActiveDataKey(ctx, "ws")
	raw, err := shop.Unwrap(oldC, k)
	if err != nil {
		t.Fatal(err)
	}
	if k.Wrapped, err = shop.Wrap(newC, k.ID, k.WorkspaceID, raw); err != nil {
		t.Fatal(err)
	}

	v2, _ := shop.New(newKey, keys)
	if got, err := v2.Decrypt(ctx, "ws", sealed); err != nil || string(got) != "secret" {
		t.Fatalf("after rewrap: %q %v", got, err)
	}
}

func TestParseKey(t *testing.T) {
	if _, err := shop.ParseKey("", "", shop.Env); !errors.Is(err, ErrNoMasterKey) {
		t.Fatalf("missing key: %v", err)
	}
	if _, err := shop.ParseKey("c2hvcnQ=", "", shop.Env); err == nil {
		t.Fatal("short key accepted")
	}
	if _, err := shop.ParseKey(GenerateKey(), "", shop.Env); err != nil {
		t.Fatal(err)
	}
}

// What an earlier version sealed opens for ever, and only for the same program.
func TestSealedBefore(t *testing.T) {
	ctx := context.Background()
	open := func(p Program, id, wrapped, sealed string) (string, error) {
		t.Helper()
		k := &DataKey{ID: id, WorkspaceID: "ws1", Active: true}
		var err error
		if k.Wrapped, err = base64.StdEncoding.DecodeString(wrapped); err != nil {
			t.Fatal(err)
		}
		keys := &MemoryKeys{}
		_ = keys.CreateDataKey(ctx, k)
		v, err := p.New([]byte("0123456789abcdef0123456789abcdef"), keys)
		if err != nil {
			t.Fatal(err)
		}
		value, _ := base64.StdEncoding.DecodeString(sealed)
		got, err := v.Decrypt(ctx, "ws1", value)
		return string(got), err
	}
	const id, wrapped, sealed = "dk_jKJYu52d0qb0vRX9",
		"xiE53gnbAeAnWJOte14NivqgnI+0XKxU5tP6J6zsXfdJqNm5VaLPuWLQaG0qDMLVxkVglXup546WuOCv",
		"TEZ2MhNka19qS0pZdTUyZDBxYjB2Ulg5qFtNu6eAIOTzLQZO3gLjSElGuTw3AUbA3uINYvKdtXf5jtc="
	if got, err := open(Program{Name: "capibox"}, id, wrapped, sealed); err != nil || got != "made up" {
		t.Errorf("sealed before: %q %v", got, err)
	}
	if got, err := open(shop, id, wrapped, sealed); !errors.Is(err, ErrWrongMasterKey) {
		t.Errorf("another program opened it: %q %v", got, err)
	}
}

func TestWhatTheErrorsSay(t *testing.T) {
	t.Setenv("SHOP_MASTER_KEY", "")
	t.Setenv("SHOP_MASTER_KEY_FILE", "")
	if _, err := shop.MasterKey(); !errors.Is(err, ErrNoMasterKey) || !strings.Contains(err.Error(), "SHOP_MASTER_KEY is not set") || !strings.Contains(err.Error(), "`shop local keygen`") {
		t.Errorf("no key: %v", err)
	}
	if _, err := (Program{}).New(key(t), &MemoryKeys{}); err == nil {
		t.Error("a vault without a program")
	}
	c, _ := MasterCipher(key(t))
	if _, err := (Program{}).Wrap(c, "id", "ws", key(t)); err == nil {
		t.Error("a data key wrapped without a program")
	}
}

func TestKeyFromAFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "master")
	if err := os.WriteFile(file, []byte(GenerateKey()+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SHOP_MASTER_KEY", "")
	t.Setenv("SHOP_MASTER_KEY_FILE", file)
	if k, err := shop.MasterKey(); err != nil || len(k) != 32 {
		t.Errorf("%d bytes, %v", len(k), err)
	}
	if _, err := shop.ParseKey("", file+"-gone", "SHOP_MASTER_KEY"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a file that is not there: %v", err)
	}
	if _, err := shop.ParseKey("*", "", "SHOP_MASTER_KEY"); err == nil {
		t.Error("not base64, and taken")
	}
}

func TestSealedJSON(t *testing.T) {
	ctx, v := context.Background(), shop.Temporary()
	sealed, err := v.EncryptJSON(ctx, "ws", map[string]string{"user": "ana"})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]string
	if err := v.DecryptJSON(ctx, "ws", sealed, &got); err != nil || got["user"] != "ana" {
		t.Errorf("%v %v", got, err)
	}
	if err := v.DecryptJSON(ctx, "other", sealed, &got); err == nil {
		t.Error("another workspace opened it")
	}
}

// A value that was cut, changed or never sealed does not open, and says so.
func TestDamagedValues(t *testing.T) {
	ctx, v := context.Background(), shop.Temporary()
	sealed, err := v.Encrypt(ctx, "ws", []byte("made up"))
	if err != nil {
		t.Fatal(err)
	}
	changed := append([]byte{}, sealed...)
	changed[len(changed)-1] ^= 1
	for what, value := range map[string][]byte{"empty": nil, "never sealed": []byte("made up"), "only the start": sealed[:4],
		"without its end": sealed[:len(sealed)-20], "one bit changed": changed} {
		if got, err := v.Decrypt(ctx, "ws", value); err == nil {
			t.Errorf("%s: opened as %q", what, got)
		}
	}
	if _, err := shop.New([]byte("short"), &MemoryKeys{}); err == nil {
		t.Error("a short master key was taken")
	}
	if _, err := v.EncryptJSON(ctx, "ws", make(chan int)); err == nil {
		t.Error("something that is not JSON was sealed")
	}
}
