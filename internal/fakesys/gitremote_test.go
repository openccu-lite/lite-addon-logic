package fakesys

import (
	"crypto/ed25519"
	"crypto/rand"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-billy/v5/memfs"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
	githttp "github.com/go-git/go-git/v5/plumbing/transport/http"
	gitssh "github.com/go-git/go-git/v5/plumbing/transport/ssh"
	"github.com/go-git/go-git/v5/storage/memory"
	"golang.org/x/crypto/ssh"
)

// The git host round trip: a clone and a push over HTTP with the token, a clone over SSH with a
// deploy key, and what it refuses.
func TestGitRemoteRoundTrip(t *testing.T) {
	g := NewGitRemote(t.TempDir())
	g.Token = GitToken
	if err := g.Create("haus"); err != nil {
		t.Fatal(err)
	}
	if err := g.Commit("haus", "programs/a.yaml", "name: A\n", "from elsewhere"); err != nil {
		t.Fatal(err)
	}
	if err := g.Commit("haus", "programs/b.yaml", "name: B\n", "and again"); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(g)
	defer srv.Close()
	auth := &githttp.BasicAuth{Username: "x", Password: GitToken}

	clone := func(url string, auth any) (*git.Repository, error) {
		o := &git.CloneOptions{URL: url}
		switch a := auth.(type) {
		case *githttp.BasicAuth:
			o.Auth = a
		case *gitssh.PublicKeys:
			o.Auth = a
		}
		return git.Clone(memory.NewStorage(), memfs.New(), o)
	}
	if _, err := clone(srv.URL+"/haus", &githttp.BasicAuth{Username: "x", Password: "nein"}); err == nil {
		t.Error("cloned with a wrong token")
	}
	if _, err := clone(srv.URL+"/weg", auth); err == nil {
		t.Error("cloned a repository that is not there")
	}
	repo, err := clone(srv.URL+"/haus", auth)
	if err != nil {
		t.Fatal(err)
	}
	wt, _ := repo.Worktree()
	f, _ := wt.Filesystem.Create("programs/c.yaml")
	_, _ = f.Write([]byte("name: C\n"))
	_ = f.Close()
	if _, err := wt.Add("programs/c.yaml"); err != nil {
		t.Fatal(err)
	}
	sig := &object.Signature{Name: "Logic", Email: "logic@localhost", When: time.Now()}
	if _, err := wt.Commit("pushed", &git.CommitOptions{Author: sig}); err != nil {
		t.Fatal(err)
	}
	if err := repo.Push(&git.PushOptions{Auth: auth}); err != nil {
		t.Fatal(err)
	}
	// somebody else's push after ours: a commit on top of the pushed one
	if err := g.Commit("haus", "programs/d.yaml", "name: D\n", "on top"); err != nil {
		t.Fatal(err)
	}

	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	addr, hostKey, err := g.ListenSSH("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	if !strings.HasPrefix(hostKey, "ssh-ed25519 ") {
		t.Errorf("host key %q", hostKey)
	}
	keys := &gitssh.PublicKeys{User: "git", Signer: signer}
	keys.HostKeyCallback = ssh.InsecureIgnoreHostKey()
	if _, err := clone("ssh://git@"+addr+"/haus", keys); err == nil {
		t.Error("cloned with a key that is not a deploy key")
	}
	g.Allow(string(ssh.MarshalAuthorizedKey(signer.PublicKey())))
	if _, err := clone("ssh://git@"+addr+"/weg", keys); err == nil {
		t.Error("cloned a repository that is not there over SSH")
	}
	repo, err = clone("ssh://git@"+addr+"/haus", keys)
	if err != nil {
		t.Fatal(err)
	}
	head, _ := repo.Head()
	c, _ := repo.CommitObject(head.Hash())
	files := []string{}
	iter, _ := c.Files()
	_ = iter.ForEach(func(f *object.File) error { files = append(files, f.Name); return nil })
	if strings.Join(files, ",") != "programs/a.yaml,programs/b.yaml,programs/c.yaml,programs/d.yaml" || c.Message != "on top" {
		t.Errorf("head %q: %v", c.Message, files)
	}
	if err := g.Commit("weg", "a", "a", "a"); err == nil {
		t.Error("a commit into a repository that is not there")
	}
}
