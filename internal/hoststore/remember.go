package hoststore

import (
	"context"
	"errors"
	"time"
)

// Remembered is what „Angemeldet bleiben“ keeps on this PC: never the password, only a token the
// Zentrale can revoke at any time. It opens nothing by itself, it only fetches a new session.
type Remembered struct {
	Account string    `json:"account"`
	Token   string    `json:"token"`
	Expires time.Time `json:"expires"`
}

// RememberStore keeps the remembered sign-in (the Windows Credential Manager in Raxoon).
type RememberStore interface {
	Load() (Remembered, bool) // false: nothing stored, or not readable now (Raxoon is locked)
	Save(Remembered) error
	Delete() (old Remembered) // the deleted entry, empty if there was none
}

// RememberDays is how long the Zentrale lets a sign-in be remembered (0 = not at all, or an older
// Zentrale). Known after NeedsLogin.
func (c *Central) RememberDays() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.rememberDays
}

func (c *Central) remembered() (Remembered, bool) {
	if c.Remember == nil {
		return Remembered{}, false
	}
	return c.Remember.Load()
}

// Forget deletes the remembered sign-in here and tells the Zentrale (in the background; if it is
// not reachable, the token there runs out by itself and nobody has it any more).
func (c *Central) Forget() {
	if c.Remember == nil {
		return
	}
	if old := c.Remember.Delete(); old.Token != "" {
		c.revoke(old.Token)
	}
}

func (c *Central) revoke(token string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = c.raw(ctx, "POST", "auth/forget", "", map[string]string{"token": token}, nil)
	}()
}

// resume fetches a new session with the remembered sign-in. false without an error: there is none,
// or the Zentrale no longer accepts it – then it is deleted here and the user has to sign in.
func (c *Central) resume(ctx context.Context) (bool, error) {
	c.resumeMu.Lock()
	defer c.resumeMu.Unlock()
	c.mu.Lock()
	valid, gen := c.sessionValid(), c.gen
	c.mu.Unlock()
	if valid { // another call was faster
		return true, nil
	}
	rem, ok := c.remembered()
	if !ok {
		return false, nil
	}
	if !time.Now().Before(rem.Expires) {
		c.Remember.Delete()
		return false, nil
	}
	var lr loginAnswer
	err := c.raw(ctx, "POST", "auth/resume", "", map[string]string{"token": rem.Token, "computer": c.Computer}, &lr)
	c.mu.Lock()
	current := gen == c.gen // else the user signed in or out meanwhile: that counts
	if err == nil && current {
		c.setSession(rem.Account, lr)
	}
	valid = c.sessionValid()
	c.mu.Unlock()
	var ae *apiError
	if errors.As(err, &ae) && ae.Status < 500 && ae.Status != 429 {
		if current {
			c.Remember.Delete()
			if c.OnRevoked != nil {
				c.OnRevoked()
			}
		}
		return valid, nil
	}
	return valid, err
}
