package workspace

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"regexp"
	"strings"
)

// loginNameLimit is the longest database login name Athena generates. It is
// well inside the MariaDB limit of 80 characters.
const loginNameLimit = 32

// LoginName returns the database login a Workspace gets in a bench (ADR-0044,
// Proposed): a_<slug>. A longer name keeps 21 characters of the slug and adds
// _ and 8 hex characters of the slug's SHA-256, so it stays deterministic and
// two long slugs with the same start do not collide.
func LoginName(slug string) string {
	name := "a_" + slug
	if len(name) <= loginNameLimit {
		return name
	}
	sum := sha256.Sum256([]byte(slug))
	return "a_" + slug[:loginNameLimit-2-1-8] + "_" + hex.EncodeToString(sum[:4])
}

// NewPassword returns a 32-byte random password as base64url text.
func NewPassword() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// passwordPattern is the alphabet NewPassword writes. Provision builds the
// statement text itself (CREATE USER cannot take placeholders on every
// server), so it refuses anything that would need escaping.
var passwordPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)

// userHostPattern limits the host part of an account to host names, IP
// addresses and the % and _ wildcards, so it is safe inside quotes.
var userHostPattern = regexp.MustCompile(`^[A-Za-z0-9._:%-]{1,60}$`)

// UserHosts returns the account hosts a Workspace login is created for. A
// loopback server gets 'localhost' and '127.0.0.1'. Any other server needs an
// explicit host (--db-user-host); there is no % default.
func UserHosts(serverHost, override string) ([]string, error) {
	if override != "" {
		if !userHostPattern.MatchString(override) {
			return nil, fmt.Errorf("the database user host %q is not valid", override)
		}
		return []string{override}, nil
	}
	if serverHost == "" || serverHost == "localhost" {
		return []string{"localhost", "127.0.0.1"}, nil
	}
	if ip := net.ParseIP(serverHost); ip != nil && ip.IsLoopback() {
		return []string{"localhost", "127.0.0.1"}, nil
	}
	return nil, fmt.Errorf("the database server %s is not on this machine; name the host the login connects from with --db-user-host", serverHost)
}

// escapeGrantName escapes the characters that are wildcards in a GRANT
// database pattern. Without it a_x on `my_db` would also cover `myXdb`.
func escapeGrantName(name string) string {
	return strings.NewReplacer(`\`, `\\`, `_`, `\_`, `%`, `\%`).Replace(name)
}

// Provision creates the Workspace's own database login on every host and
// grants it ALL PRIVILEGES on that one database, never *.*. CREATE USER has no
// IF NOT EXISTS, so a login that already exists fails and is never adopted.
// With retry set, a login left by an interrupted run of the same creation is
// kept and its password is set again; the caller must pass the password it
// saved on the first attempt. admin must be a login that may create users.
func Provision(ctx context.Context, admin *sql.DB, slug string, hosts []string, password string, retry bool) error {
	if err := ValidateSlug(slug); err != nil {
		return err
	}
	if len(hosts) == 0 {
		return errors.New("a database user host is required")
	}
	if !passwordPattern.MatchString(password) {
		return errors.New("the generated database password has an unexpected form")
	}
	user := LoginName(slug)
	for _, host := range hosts {
		if !userHostPattern.MatchString(host) {
			return fmt.Errorf("the database user host %q is not valid", host)
		}
		account := fmt.Sprintf("'%s'@'%s'", user, host)
		create := "CREATE USER "
		if retry {
			create = "CREATE USER IF NOT EXISTS "
		}
		if _, err := admin.ExecContext(ctx, create+account+" IDENTIFIED BY '"+password+"'"); err != nil {
			return fmt.Errorf("create database login %s: %w", account, redactPassword(err, password))
		}
		if retry {
			if _, err := admin.ExecContext(ctx, "ALTER USER "+account+" IDENTIFIED BY '"+password+"'"); err != nil {
				return fmt.Errorf("reset database login %s: %w", account, redactPassword(err, password))
			}
		}
		grant := fmt.Sprintf("GRANT ALL PRIVILEGES ON `%s`.* TO %s", escapeGrantName(slug), account)
		if _, err := admin.ExecContext(ctx, grant); err != nil {
			return fmt.Errorf("grant on database %q to %s: %w", slug, account, err)
		}
	}
	return nil
}

// redactPassword keeps the password out of an error that echoes the statement.
func redactPassword(err error, password string) error {
	if err == nil || !strings.Contains(err.Error(), password) {
		return err
	}
	return errors.New(strings.ReplaceAll(err.Error(), password, "[hidden]"))
}

// DropLogin drops the Workspace login on its hosts. It refuses any user name
// other than LoginName(slug), so root or an older shared login is never
// dropped. A missing account is not an error.
func DropLogin(ctx context.Context, admin *sql.DB, slug, user string, hosts []string) error {
	if err := ValidateSlug(slug); err != nil {
		return err
	}
	if user != LoginName(slug) {
		return fmt.Errorf("database login %q is not the one Athena created for %q; it is not dropped", user, slug)
	}
	for _, host := range hosts {
		if !userHostPattern.MatchString(host) {
			return fmt.Errorf("the database user host %q is not valid", host)
		}
		if _, err := admin.ExecContext(ctx, fmt.Sprintf("DROP USER IF EXISTS '%s'@'%s'", user, host)); err != nil {
			return fmt.Errorf("drop database login %s@%s: %w", user, host, err)
		}
	}
	return nil
}
