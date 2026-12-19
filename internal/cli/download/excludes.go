package download

// DefaultExcludes returns the patterns that are always excluded from the archive.
// session.lock is held by the running server and is useless, or harmful, in a copy of the world.
func DefaultExcludes() []string {
	return []string{"session.lock"}
}

// BuildExcludes merges DefaultExcludes, the excludes in the spec and those given on the command line.
// It keeps the first occurrence of each pattern and drops empty ones.
func BuildExcludes(specExcludes, flagExcludes []string) []string {
	seen := make(map[string]struct{})
	var excludes []string
	for _, list := range [][]string{DefaultExcludes(), specExcludes, flagExcludes} {
		for _, ex := range list {
			if ex == "" {
				continue
			}
			if _, ok := seen[ex]; ok {
				continue
			}
			seen[ex] = struct{}{}
			excludes = append(excludes, ex)
		}
	}
	return excludes
}
