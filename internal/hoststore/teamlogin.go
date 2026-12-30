package hoststore

import (
	"context"
	"errors"
	"fmt"

	"termix-explorer/internal/hostsource"
	"termix-explorer/internal/termix"
)

// Team logins: shared passwords and SSH keys the Zentrale keeps (concept
// docs/konzepte/raxoon-3.0.md, section 7).

// TeamLogin is a team login with its secret. It only lives in memory while a
// connection is being built: never store, log or show it.
type TeamLogin struct {
	ID         int
	Name       string
	Key        bool // Secret is a private SSH key, else a password
	Username   string
	Secret     string
	Passphrase string
	Host       termix.Host // the host as the Zentrale has it now: the secret may only go there
}

// String keeps the secret out of messages and logs, whatever prints the value.
func (t TeamLogin) String() string   { return fmt.Sprintf("Team-Zugang %d", t.ID) }
func (t TeamLogin) GoString() string { return t.String() }

// RevealTeamLogin fetches the team login of host id. The Zentrale checks the
// rights and records every call. The errors are texts for the user.
func (c *Central) RevealTeamLogin(ctx context.Context, id int) (TeamLogin, error) {
	var out struct {
		CredentialID                             int
		Name, Kind, Username, Secret, Passphrase string
		Host                                     termix.Host
	}
	err := c.do(ctx, "POST", fmt.Sprintf("hosts/%d/credential/secret", id), nil, &out)
	if err != nil {
		return TeamLogin{}, teamError(ctx, err)
	}
	if out.Host.ID != id || out.Host.IP == "" || out.Secret == "" || out.Kind != "password" && out.Kind != "key" {
		return TeamLogin{}, errTeamAnswer
	}
	return TeamLogin{ID: out.CredentialID, Name: out.Name, Key: out.Kind == "key", Username: out.Username,
		Secret: out.Secret, Passphrase: out.Passphrase, Host: out.Host}, nil
}

var errTeamAnswer = errors.New("Die Zentrale hat unerwartet geantwortet.")

func teamError(ctx context.Context, err error) error {
	var ae *apiError
	var ue *unreachableError
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		return ctx.Err()
	case errors.Is(err, hostsource.ErrLoginNeeded):
		return errors.New("Du bist nicht mehr an der Zentrale angemeldet. Bitte die Serverliste neu laden und anmelden.")
	case errors.Is(err, hostsource.ErrPasswordChange), errors.Is(err, hostsource.ErrCertificate):
		return err
	case errors.As(err, &ae):
		if ae.Status == 404 {
			return errors.New("Er wurde gelöscht oder ist diesem Server nicht mehr zugeordnet. Bitte die Serverliste neu laden.")
		}
		return errors.New(ae.Msg) // written for the user: not entitled, no right to connect, no master key
	case errors.As(err, &ue), ctx.Err() != nil:
		return errors.New("Die Zentrale ist nicht erreichbar. Ohne sie gibt es keinen Team-Zugang.")
	}
	return errTeamAnswer // never pass on what a broken answer contained
}

// AssignTeamLogin puts team login credentialID at host id (0 = none).
func (c *Central) AssignTeamLogin(ctx context.Context, id, credentialID int) (hostsource.HostAccess, error) {
	var o hostOut
	if err := c.do(ctx, "PUT", fmt.Sprintf("hosts/%d/credential", id), map[string]int{"credentialId": credentialID}, &o); err != nil {
		return hostsource.HostAccess{}, err
	}
	c.remember(o)
	return o.access(), nil
}

// HostAccess asks for the rights and the team login of host id as they are now.
func (c *Central) HostAccess(ctx context.Context, id int) (hostsource.HostAccess, error) {
	var o hostOut
	if err := c.do(ctx, "GET", fmt.Sprintf("hosts/%d", id), nil, &o); err != nil {
		return hostsource.HostAccess{}, err
	}
	c.remember(o)
	return o.access(), nil
}
