package gx

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"
)

const userSessionPrefix = "z.user."

type SessionTarget struct {
	Host    string
	Session string
	Labels  string
}

func ResolveSession(args ...string) (SessionTarget, error) {
	if len(args) != 1 && len(args) != 2 {
		return SessionTarget{}, errors.New("expected <ssh-host> and optional <session>")
	}

	host := strings.TrimSpace(args[0])
	if err := validateHost(host); err != nil {
		return SessionTarget{}, err
	}

	if len(args) == 2 {
		session, err := validateSession(args[1])
		if err != nil {
			return SessionTarget{}, err
		}
		return SessionTarget{Host: host, Session: session}, nil
	}

	return SessionTarget{Host: host}, nil
}

func localSessionTarget(session string) (SessionTarget, error) {
	if session == "" {
		return SessionTarget{}, nil
	}
	validated, err := validateSession(session)
	if err != nil {
		return SessionTarget{}, err
	}
	return SessionTarget{Session: validated}, nil
}

func validateSession(session string) (string, error) {
	trimmed := strings.TrimSpace(session)
	if trimmed == "" {
		return "", errors.New("session cannot be empty")
	}
	return trimmed, nil
}

func (c *Companion) User(ctx context.Context, target SessionTarget, command []string) error {
	if target.Session != "" && target.Host != "" {
		return c.Attach(ctx, target, command)
	}

	preflight, err := c.sessionPreflight(ctx, target.Host)
	if err != nil {
		return err
	}
	if target.Session == "" {
		target.Session = strings.TrimPrefix(nextNumberedSession(preflight.Names, preflight.Prefix+userSessionPrefix), preflight.Prefix)
	}
	return c.attachInteractive(ctx, target, command)
}

func nextNumberedSession(names []string, prefix string) string {
	sessions := make(map[string]struct{}, len(names))
	for _, existing := range names {
		sessions[existing] = struct{}{}
	}
	for candidate := 1; ; candidate++ {
		name := fmt.Sprintf("%s%d", prefix, candidate)
		if _, exists := sessions[name]; !exists {
			return name
		}
	}
}

type sessionSnapshot struct {
	Names           []string
	Prefix, Current string
}

func (c *Companion) shortSessionNames(ctx context.Context, host string) ([]string, error) {
	snapshot, err := c.sessionPreflight(ctx, host)
	return snapshot.Names, err
}

func (c *Companion) sessionPreflight(ctx context.Context, host string) (sessionSnapshot, error) {
	marker := c.missingMarker()
	hint := "gx install"
	if host != "" {
		hint += " " + host
	}
	script := `if test -x "$HOME/.local/bin/zmx" && test -x "$HOME/.local/bin/zmx.bin"; then ` +
		`printf '%s\n%s\n' "GX_PREFIX=${ZMX_SESSION_PREFIX:-}" "GX_CURRENT=${ZMX_SESSION:-}"; exec "$HOME/.local/bin/zmx" list --short; else printf '%s\n%s\n' ` + shellQuote(marker) + " " +
		shellQuote("zmx is not installed; run: "+hint) + ` >&2; exit 127; fi`
	out, err := c.installer(host).Output(ctx, script)
	if err != nil {
		var outputErr *processOutputError
		if errors.As(err, &outputErr) && isMissingZMX(err, outputErr.Stderr, marker) {
			return sessionSnapshot{}, errZMXMissing
		}
		return sessionSnapshot{}, fmt.Errorf("list zmx sessions%s: %w", targetSuffix(host), err)
	}
	snapshot := sessionSnapshot{}
	for index, line := range nonEmptyLines(string(out)) {
		if index == 0 && strings.HasPrefix(line, "GX_PREFIX=") {
			snapshot.Prefix = strings.TrimPrefix(line, "GX_PREFIX=")
		} else if index == 1 && strings.HasPrefix(line, "GX_CURRENT=") {
			snapshot.Current = strings.TrimPrefix(line, "GX_CURRENT=")
		} else {
			snapshot.Names = append(snapshot.Names, line)
		}
	}
	return snapshot, nil
}

func validateHost(host string) error {
	if host == "" {
		return errors.New("ssh-host cannot be empty")
	}
	if strings.HasPrefix(host, "-") {
		return errors.New("ssh-host cannot start with '-'")
	}
	if strings.IndexFunc(host, unicode.IsSpace) >= 0 {
		return errors.New("ssh-host cannot contain whitespace")
	}
	if strings.IndexFunc(host, unicode.IsControl) >= 0 {
		return errors.New("ssh-host cannot contain control characters")
	}
	if strings.Contains(host, ":") {
		return errors.New("ssh-host cannot contain ':'; define an OpenSSH Host alias instead")
	}
	return nil
}
