package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The address is put together here so that this file passes the check itself.
const at = "@"

func TestCheckPrivate(t *testing.T) {
	support := "support" + at + "github.com"
	for _, c := range []struct {
		name, file, message string
		ok                  bool // for the last commit alone
	}{
		{"nothing private", "hello", "docs: hello", true},
		{"example data", "ana" + at + "example.com 203.0.113.10 /home/user postgres://tool:password" + at + "db.example.com", "docs: hello", true},
		{"a file named with an at sign", at + "AGENTS.md", "docs: hello", true},
		{"what only looks like an e-mail", "git" + at + "github.com:ana/shop.git https://ana:SECRET-token" + at + "acme.zendesk.com 19:abc" + at + "thread.tacv2", "docs: hello", true},
		{"an address that ends like one of those", "legit" + at + "shop.io", "docs: hello", false},
		{"a host that only looks like the example", "ana" + at + "myexample.com", "docs: hello", false},
		{"Dependabot's signature", "hello", "ci: bump\n\nSigned-off-by: dependabot[bot] <" + support + ">", true},
		{"the same address elsewhere in a message", "hello", "ci: ask " + support, false},
		{"the same address signed by another", "hello", "ci: bump\n\nSigned-off-by: Ana <" + support + ">", false},
		{"the same address in a file", "Signed-off-by: dependabot[bot] <" + support + ">", "docs: hello", false},
		{"an address after an escaped null", `printf '\060\000'` + "\nana" + at + "shop.io", "docs: hello", false},
		{"another address beside the signature", "hello", "ci: ana" + at + "shop.io\n\nSigned-off-by: dependabot[bot] <" + support + ">", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRepository(t)
			r.commit("start", "start")
			r.commit(c.file, c.message)
			out, err := r.run("sh", "-c", script, "check-private", "HEAD~1", "HEAD")
			if (err == nil) != c.ok || (!c.ok && !strings.Contains(out, "E-mail addresses")) {
				t.Errorf("%v\n%s", err, out)
			}
		})
	}
}

// What is not an address, and the home folder of the program's own service.
func TestCheckPrivateFindsMore(t *testing.T) {
	const key = "-----BEGIN PRIVATE " + "KEY-----"
	for _, c := range []struct{ name, module, file, want string }{
		{"a home folder", "", "/home/" + "bea/x", "Folders of someone's machine"},
		{"the home of another program", "example.test/tool", "/home/" + "bea/x", "Folders of someone's machine"},
		{"the home of the program", "example.test/bea", "/home/" + "bea/x", ""},
		{"a public address", "", "8.8.4.4 203.0.113.10 81.2.69." + "142", "Public IP addresses"},
		{"a key", "", key, "Private keys"},
		{"a text of a test that is not a key", "", `"` + key + `"`, ""},
	} {
		r := newRepository(t)
		r.commit("start", "start")
		if c.module != "" {
			if err := os.WriteFile(filepath.Join(r.dir, "go.mod"), []byte("module "+c.module+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		r.commit(c.file, "docs: hello")
		out, err := r.run("sh", "-c", script, "check-private", "HEAD~1", "HEAD")
		if (err == nil) != (c.want == "") || !strings.Contains(out, c.want) {
			t.Errorf("%s: %v\n%s", c.name, err, out)
		}
	}
}

// The first push of a repository shows every commit, and what a later one
// took out is still in them.
func TestCheckPrivateBeforeTheFirstPush(t *testing.T) {
	r := newRepository(t)
	r.commit("start", "start")
	r.commit("hello", "docs: hello")
	if out, err := r.run("sh", "-c", script, "check-private", "all", "HEAD"); err != nil {
		t.Errorf("nothing private: %v\n%s", err, out)
	}
	r.commit("ana"+at+"shop.io", "docs: hello")
	r.commit("hello", "docs: take the address out")
	if out, err := r.run("sh", "-c", script, "check-private", "HEAD~2", "HEAD"); err != nil {
		t.Errorf("the change as a whole adds nothing private: %v\n%s", err, out)
	}
	if out, err := r.run("sh", "-c", script, "check-private", "all", "HEAD"); err == nil || !strings.Contains(out, "ana"+at+"shop.io") {
		t.Errorf("an address in an old commit: %v\n%s", err, out)
	}
	if out, err := r.run("sh", "-c", script, "check-private", "nowhere", "HEAD"); err == nil || !strings.Contains(out, "unknown revision") {
		t.Errorf("a base there is not: %v\n%s", err, out)
	}
}

// repository is a Git repository with one file.
type repository struct {
	t   *testing.T
	dir string
}

func newRepository(t *testing.T) repository {
	t.Helper()
	r := repository{t, t.TempDir()}
	if out, err := r.run("git", "init", "-q"); err != nil {
		t.Fatal(out, err)
	}
	return r
}

func (r repository) run(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = r.dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (r repository) commit(text, message string) {
	r.t.Helper()
	if err := os.WriteFile(filepath.Join(r.dir, "a.txt"), []byte(text+"\n"), 0o644); err != nil {
		r.t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "-A"}, {"-c", "user.name=t", "-c", "user.email=t" + at + "example.com", "commit", "-q", "-m", message}} {
		if out, err := r.run("git", args...); err != nil {
			r.t.Fatal(out, err)
		}
	}
}
