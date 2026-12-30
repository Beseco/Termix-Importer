package hoststore

import (
	"context"
	"errors"
	"io"
	"os"
	"time"

	"termix-explorer/internal/zentraleupdate"
)

// Update of the Zentrale with a signed package. Raxoon only delivers it; whether it is genuine,
// newer and fitting is decided by the Zentrale.

// ErrNoUpdates: the Zentrale is older than 3.3 and does not know update packages.
var ErrNoUpdates = errors.New("Diese Zentrale kann sich noch nicht selbst aktualisieren. Der Schritt auf 3.3 geht einmal über die Konsole des Servers")

// UpdateStatus is what the Zentrale tells about updates.
type UpdateStatus struct {
	Version string                  `json:"version"`
	Ready   bool                    `json:"ready"` // has a release key, so it can check packages
	Busy    bool                    `json:"busy"`
	Last    *zentraleupdate.Outcome `json:"last"`
}

// UpdateOffer is the version in a package the Zentrale would accept.
type UpdateOffer struct {
	Version string `json:"version"`
	Current string `json:"current"`
}

func noUpdates(err error) error {
	var ae *apiError
	if errors.As(err, &ae) && (ae.Status == 404 || ae.Status == 405) {
		return ErrNoUpdates
	}
	return err
}

func (c *Central) UpdateStatus(ctx context.Context) (st UpdateStatus, err error) {
	return st, noUpdates(c.do(ctx, "GET", "admin/update", nil, &st))
}

type packageBody struct {
	file     *os.File
	size     int64
	progress func(percent int)
}

func (b *packageBody) mime() string  { return "application/octet-stream" }
func (b *packageBody) length() int64 { return b.size }
func (b *packageBody) reader() io.Reader {
	return &countingReader{r: io.NewSectionReader(b.file, 0, b.size), body: b, last: -1}
}

type countingReader struct {
	r    io.Reader
	body *packageBody
	done int64
	last int
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.done += int64(n)
	if pc := int(c.done * 100 / c.body.size); c.body.progress != nil && pc != c.last {
		c.last = pc
		c.body.progress(pc)
	}
	return n, err
}

func packageSize(f *os.File) (int64, error) {
	st, err := f.Stat()
	if err != nil {
		return 0, err
	}
	if !st.Mode().IsRegular() || st.Size() == 0 || st.Size() > zentraleupdate.MaxPackage {
		return 0, zentraleupdate.ErrNotPackage
	}
	return st.Size(), nil
}

// CheckUpdate sends only the beginning of the package; the Zentrale checks signature, version and system.
func (c *Central) CheckUpdate(ctx context.Context, f *os.File) (o UpdateOffer, err error) {
	size, err := packageSize(f)
	if err != nil {
		return o, err
	}
	err = c.do(ctx, "POST", "admin/update/check", &packageBody{file: f, size: min(size, zentraleupdate.HeadSize)}, &o)
	if err == nil && !zentraleupdate.ValidVersion(o.Version) {
		err = errors.New("Ungültige Antwort der Zentrale")
	}
	return o, noUpdates(err)
}

// SendUpdate uploads the package. Without an error the Zentrale has accepted it and switches by itself.
func (c *Central) SendUpdate(ctx context.Context, f *os.File, progress func(percent int)) (o UpdateOffer, err error) {
	size, err := packageSize(f)
	if err != nil {
		return o, err
	}
	return o, noUpdates(c.do(ctx, "POST", "admin/update", &packageBody{f, size, progress}, &o))
}

// ErrUpdateTimeout: no result within the time limit; the Zentrale may still be busy.
var ErrUpdateTimeout = errors.New("Die Zentrale hat sich in der erwarteten Zeit nicht zurückgemeldet. Bei einer großen Datenbank kann der Wechsel länger dauern. Bitte in einigen Minuten noch einmal nachsehen; bleibt sie weg, hilft das Protokoll am Server (docker compose logs)")

// UpdateResult is how the switch ended. LoginNeeded: the Zentrale restarted and the user has to sign in again.
type UpdateResult struct {
	OK          bool   `json:"ok"`
	Version     string `json:"version"` // running now
	Message     string `json:"message"` // reason if not OK, "" = only known after signing in
	Backup      string `json:"backup"`
	LoginNeeded bool   `json:"loginNeeded"`
}

// WaitUpdate waits until the Zentrale answers with the new version or is back with the old one.
// It never waits longer than ctx.
func (c *Central) WaitUpdate(ctx context.Context, o UpdateOffer, poll time.Duration) (UpdateResult, error) {
	c.mu.Lock()
	token := c.token
	c.mu.Unlock()
	for {
		select {
		case <-ctx.Done():
			return UpdateResult{}, ErrUpdateTimeout
		case <-time.After(poll):
		}
		v, err := c.Version(ctx)
		if errors.Is(err, ErrFingerprintChanged) {
			return UpdateResult{}, err
		}
		if err != nil || v == "" {
			continue // switching: nobody answers, or only from inside
		}
		// The old session tells whether this is still the program from before.
		var st UpdateStatus
		err = c.raw(ctx, "GET", "admin/update", token, nil, &st)
		var ae *apiError
		restarted := errors.As(err, &ae) && ae.Status == 401
		if !restarted && (err != nil || st.Busy) {
			continue
		}
		res := UpdateResult{OK: v == o.Version, Version: v}
		if restarted {
			st = UpdateStatus{}
			if res.LoginNeeded = !c.signInAgain(ctx, token); !res.LoginNeeded {
				st, _ = c.UpdateStatus(ctx)
			}
			if st.Busy { // only the session ran out, the switch is still to come
				c.mu.Lock()
				token = c.token
				c.mu.Unlock()
				continue
			}
		}
		if st.Last != nil && st.Last.To == o.Version {
			res.Backup = st.Last.Backup
			if !res.OK {
				res.Message = st.Last.Message
			}
		}
		return res, nil
	}
}

// signInAgain replaces the session that ended with the expected restart. This is no withdrawal by the
// Zentrale, so the offline copy stays (unlike in do).
func (c *Central) signInAgain(ctx context.Context, old string) bool {
	c.mu.Lock()
	if c.token == old {
		c.token, c.mustChange = "", false
	}
	c.mu.Unlock()
	return c.login(ctx) == nil
}
