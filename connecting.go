package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"termix-explorer/internal/logins"
	"termix-explorer/internal/sshterm"
	"termix-explorer/internal/termix"
)

// Building a connection: what the tab shows meanwhile, what goes to the log,
// and how an attempt is cancelled.

// emitEvent sends an event to the UI; replaced in tests.
var emitEvent = func(ctx context.Context, name string, data ...any) { runtime.EventsEmit(ctx, name, data...) }

// begin registers a connection attempt of tab sid. A running attempt of the same
// tab is ended. The returned function must be called when the attempt is over.
func (s *sessions) begin(sid string) (context.Context, func()) {
	ctx, cancel := context.WithCancel(context.Background())
	p := &cancel
	s.mu.Lock()
	if old := s.pending[sid]; old != nil {
		(*old)()
	}
	s.pending[sid] = p
	s.mu.Unlock()
	return ctx, func() {
		s.mu.Lock()
		if s.pending[sid] == p {
			delete(s.pending, sid)
		}
		s.mu.Unlock()
		cancel()
	}
}

// cancel ends a running attempt of tab sid.
func (s *sessions) cancel(sid string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c := s.pending[sid]; c != nil {
		(*c)()
	}
}

// stepText is what the tab shows while waiting.
func stepText(s sshterm.Step, addr string) string {
	switch s {
	case sshterm.StepHandshake:
		return addr + " antwortet, die sichere Verbindung wird aufgebaut …"
	case sshterm.StepLogin:
		return "Anmeldung an " + addr + " läuft …"
	case sshterm.StepAgentList:
		return "Warte auf den SSH-Schlüssel. Ist Bitwarden gesperrt? Dann bitte dort entsperren …"
	case sshterm.StepAgentSign:
		return "Bitte in Bitwarden auf „Autorisieren“ klicken. Die Frage erscheint im Bitwarden-Fenster. Es kann hinter Raxoon oder im Infobereich neben der Uhr liegen …"
	case sshterm.StepAgentTurn:
		return "Bitwarden fragt noch für eine andere Verbindung nach. Bitte diese Frage zuerst beantworten …"
	case sshterm.StepShell:
		return "Angemeldet, die Konsole wird geöffnet …"
	case sshterm.StepFiles:
		return "Angemeldet, die Dateiübertragung wird gestartet …"
	case sshterm.StepState:
		return "Angemeldet, die Werte werden abgefragt …"
	case sshterm.StepVNCHello:
		return addr + " antwortet, die Bildschirmübertragung wird aufgebaut …"
	case sshterm.StepVNCLogin:
		return "Anmeldung an " + addr + " läuft …"
	case sshterm.StepVNCScreen:
		return "Angemeldet, warte auf das Bild …"
	}
	return "Verbinde mit " + addr + " …"
}

// status tells tab sid ("" = every connecting tab) what the attempt waits for
// and for how many seconds at most (0 = for the user, without a limit).
func (a *App) status(sid, text string, limit time.Duration) {
	if a.ctx != nil {
		emitEvent(a.ctx, "session:status", sid, text, int(limit/time.Second))
	}
}

func (a *App) sshConfig(ctx context.Context, sid string, h termix.Host) sshterm.Config {
	return a.stepConfig(ctx, sid, "SSH", h)
}

// stepConfig is the configuration for one attempt of tab sid; kind is for the log.
func (a *App) stepConfig(ctx context.Context, sid, kind string, h termix.Host) sshterm.Config {
	cfg := sshterm.DefaultConfig(a.store.Dir)
	cfg.Ctx = ctx
	cfg.OnStep = func(s sshterm.Step, addr string, limit time.Duration) {
		log.Printf("%s Host %d: %s %s (höchstens %v)", kind, h.ID, s, addr, limit)
		a.status(sid, stepText(s, addr), limit)
	}
	cfg.OnAgent = func(s string) { log.Printf("%s Host %d: SSH-Agent: %s", kind, h.ID, s) }
	cfg.OnAgentSkipped = func(err error) { log.Printf("%s Host %d: SSH-Agent übersprungen: %v", kind, h.ID, err) }
	return cfg
}

// logAttempt notes how a host is about to be connected. Never a secret or a user name.
func (a *App) logAttempt(kind string, h termix.Host, typed bool) {
	how := "ohne Anmeldeprofil"
	if c := a.teamLoginAt(h.ID); c != nil {
		how = fmt.Sprintf("Team-Zugang Nr. %d", c.ID)
	} else if name := logins.FromTags(h.Tags); name != "" {
		r := a.resolveProfile(name, false)
		how = "Anmeldeprofil nicht vorhanden"
		if r.Found {
			how = fmt.Sprintf("Anmeldeprofil Art=%s, Speichern erlaubt=%v, Benutzer im Profil=%v", r.Method, r.CanRemember, r.User != "")
		}
	}
	log.Printf("%s Host %d (%s): Verbindungsaufbau, %s, Passwort eingegeben=%v", kind, h.ID,
		net.JoinHostPort(h.IP, strconv.Itoa(h.Port)), how, typed)
}

func logResult(kind string, id int, r *SSHResult) {
	if r.OK {
		log.Printf("%s Host %d: verbunden", kind, id)
		return
	}
	log.Printf("%s Host %d: nicht verbunden (%s): %s", kind, id, r.Code, r.Message)
}

// caught turns a crash in f into an error result: without it the tab would
// never get an answer and wait forever.
func caught(kind string, id int, r *SSHResult) {
	if e := recover(); e != nil {
		log.Printf("%s Host %d: interner Fehler: %v", kind, id, e)
		*r = SSHResult{Code: "error", Message: "Interner Fehler beim Verbinden. Einzelheiten stehen im Protokoll raxoon.log."}
	}
}

// rdpStartLimit is how long the RDP helper may take until its window is there.
var rdpStartLimit = 30 * time.Second

// rdpWatch ends an RDP start that never shows a window.
type rdpWatch struct {
	timer *time.Timer
	late  atomic.Bool
}

func watchRDP(end func()) *rdpWatch {
	w := &rdpWatch{}
	w.timer = time.AfterFunc(rdpStartLimit, func() {
		w.late.Store(true)
		end()
	})
	return w
}

func (w *rdpWatch) stop() { w.timer.Stop() }

// message is the reason shown when the session has ended with msg.
func (w *rdpWatch) message(msg string) string {
	if w.late.Load() {
		return fmt.Sprintf("Remote Desktop ist nach %d Sekunden noch nicht gestartet und wurde beendet. Bitte erneut versuchen.", int(rdpStartLimit/time.Second))
	}
	if strings.HasPrefix(msg, "Verbindung nicht möglich") {
		return msg + ". Ist der Server eingeschaltet und erreichbar, und stimmen Benutzer und Passwort?"
	}
	return msg
}
