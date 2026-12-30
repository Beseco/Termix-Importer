package sshterm

import (
	"encoding/base64"
	"runtime"
	"strings"
	"sync"
	"testing"

	"golang.org/x/crypto/ssh"
)

// The log says what the agent was asked and when it answered, never keys.
func TestAgentNotes(t *testing.T) {
	p := startAskingAgent(t)
	addr, hk := testServer(t)
	host, port := split(addr)
	cfg := cfgFor(t)
	cfg.AgentPipe = p.pipe
	var mu sync.Mutex
	var notes []string
	cfg.OnAgent = func(s string) { mu.Lock(); notes = append(notes, s); mu.Unlock() }
	r := try(func() error {
		s, err := Connect(cfg, Target{Address: host, Port: port, User: "deploy", NeedAgent: true, TrustKey: ssh.FingerprintSHA256(hk.PublicKey())},
			func([]byte) {}, func(error) {})
		if err == nil {
			s.Close()
		}
		return err
	})
	p.answer(p.question(), "ja")
	if err := within(t, r); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	all := strings.Join(notes, "\n")
	t.Log("\n" + all)
	want := []string{"Schlüsselliste nach ", "Anfrage vollständig gesendet", "Signatur nach "}
	if runtime.GOOS == "windows" {
		want = append(want, ".exe darf in den Vordergrund")
	}
	for _, w := range want {
		if !strings.Contains(all, w) {
			t.Errorf("fehlt: %s", w)
		}
	}
	pub, _ := ssh.NewPublicKey(clientPub)
	if strings.Contains(all, base64.StdEncoding.EncodeToString(pub.Marshal())) || strings.Contains(all, "deploy") {
		t.Error("Schlüssel oder Benutzer im Protokoll")
	}
}
