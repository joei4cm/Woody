package agent

import (
	"os"
	"path/filepath"
)

// ProjectChecks never reads script text. The chosen literal argv is shown
// before confirmation; saved per-project settings always win.
func ProjectChecks(root string) []string {
	if root == "" {
		return nil
	}
	has := func(name string) bool {
		v, e := os.Lstat(filepath.Join(root, name))
		return e == nil && v.Mode().IsRegular()
	}
	var options []string
	if has("go.mod") || has("go.work") {
		options = append(options, "go test ./...", "go vet ./... && go test ./...")
	}
	if has("Cargo.toml") {
		options = append(options, "cargo test --workspace")
	}
	if has("package.json") {
		cmd := "npm test"
		if has("pnpm-lock.yaml") {
			cmd = "pnpm test"
		} else if has("yarn.lock") {
			cmd = "yarn test"
		} else if has("bun.lock") || has("bun.lockb") {
			cmd = "bun test"
		}
		options = append(options, cmd)
	}
	if has("pyproject.toml") || has("pytest.ini") || has("requirements.txt") {
		options = append(options, "python -m pytest")
	}
	if has("pom.xml") {
		options = append(options, "mvn test")
	}
	if has("build.gradle") || has("build.gradle.kts") {
		options = append(options, "gradle test")
	}
	if has("pubspec.yaml") {
		options = append(options, "flutter test")
	}
	if has("Package.swift") {
		options = append(options, "swift test")
	}
	return options
}
