package run

// WHY: RED-phase stub — the loader's contract is pinned by dotenv_test.go; the implementation
// follows in the green phase.

// WHY: LoadDotEnv fills the process environment from .env.local and .env in dir, never
// overwriting a variable that is already set, and returns the warnings for the caller to print.
func LoadDotEnv(dir string) ([]string, error) {
	return nil, nil
}

// WHY: the parse step is separate so the file format is testable without the environment.
func parseEnvFile(data []byte) map[string]string {
	return nil
}
