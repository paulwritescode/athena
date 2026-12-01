package workspace

import "os"

// TestServerURL returns the MariaDB server login of the Athena home that the
// current directory and the real user environment reach, for test helpers
// that need a server and have no ATHENA_TEST_DATABASE_URL. It reads only: it
// never renames, creates or writes a file, and it returns false when no home
// exists, the home is not MariaDB, or the login cannot be built. The caller
// must keep the value out of logs and output.
func TestServerURL() (string, bool) {
	userHome, _ := os.UserHomeDir()
	choice, err := Locate(LocateOptions{
		Env:      os.Getenv("ATHENA_HOME"),
		Start:    ".",
		UserHome: userHome,
		ReadOnly: true,
	})
	if err != nil {
		return "", false
	}
	home, err := LoadHome(choice.Dir)
	if err != nil || home.Database.Driver != DriverMariaDB {
		return "", false
	}
	url, err := ServerURLFor(DriverMariaDB, choice.Dir, "")
	if err != nil || url == "" {
		return "", false
	}
	return url, true
}
