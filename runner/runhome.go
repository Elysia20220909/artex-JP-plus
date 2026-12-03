package runner

import "slices"

// HomeDirName is the folder, inside a run's work folder, that the run's commands get as HOME
// (their TMPDIR is its "tmp"). A run is a task (data/tasks/<id>, shared by the task's agents) or
// a chat session (data/sessions/<id>).
const HomeDirName = ".artex-home"

// runHome returns the HOME for a command whose working directory is dir.
//
// Not implemented yet: every command keeps the runner's own HOME (RFC 0004, #175). The tests in
// runhome_test.go and runner_test.go say what it must do, and fail until it does.
func runHome(dataDir, dir string) (string, error) {
	return "", nil
}

// commandEnv is the environment of a command in the runner: the runner's own (base) and what the
// relay forwarded. home is not used yet.
func commandEnv(base, forwarded []string, home string) []string {
	return append(slices.Clone(base), forwarded...)
}
