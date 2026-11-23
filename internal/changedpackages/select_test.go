package changedpackages_test

import (
	"slices"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/changedpackages"
)

func packagesAt(directories ...string) func(string) bool {
	return func(directory string) bool {
		return slices.Contains(directories, directory)
	}
}

func assertSelected(t *testing.T, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("selected %v, want %v", got, want)
	}
}

func TestSelectReturnsThePackageOfAChangedGoFile(t *testing.T) {
	got := changedpackages.Select([]string{"internal/identity/email.go"}, packagesAt("internal/identity"))

	assertSelected(t, got, "./internal/identity")
}

func TestSelectIgnoresFilesOutsideGoPackages(t *testing.T) {
	got := changedpackages.Select(
		[]string{"README.md", "docs/adr/0001-use-go-for-backend.md", ".github/workflows/ci.yml", "scripts/gates"},
		packagesAt("internal/identity"),
	)

	assertSelected(t, got)
}

func TestSelectIgnoresDocumentationInsideAPackage(t *testing.T) {
	got := changedpackages.Select([]string{"internal/identity/notes.md"}, packagesAt("internal/identity"))

	assertSelected(t, got)
}

func TestSelectMapsAnEmbeddedFileToItsNearestPackage(t *testing.T) {
	got := changedpackages.Select(
		[]string{"internal/postgres/migrations/0001_platform_admin_login.sql"},
		packagesAt("internal/postgres"),
	)

	assertSelected(t, got, "./internal/postgres")
}

func TestSelectReturnsEachPackageOnceInOrder(t *testing.T) {
	got := changedpackages.Select(
		[]string{"internal/totp/totp.go", "cmd/meet-flow/run.go", "internal/totp/totp_test.go"},
		packagesAt("internal/totp", "cmd/meet-flow"),
	)

	assertSelected(t, got, "./cmd/meet-flow", "./internal/totp")
}

func TestSelectSkipsAPackageThatNoLongerExists(t *testing.T) {
	got := changedpackages.Select([]string{"internal/removed/gone.go"}, packagesAt("internal/identity"))

	assertSelected(t, got)
}

func TestSelectReturnsEveryPackageWhenSharedBuildInputsChange(t *testing.T) {
	for _, file := range []string{"go.mod", "go.sum", ".golangci.yml", "internal/gorules/rules.go"} {
		t.Run(file, func(t *testing.T) {
			got := changedpackages.Select(
				[]string{"internal/totp/totp.go", file},
				packagesAt("internal/totp", "internal/gorules"),
			)

			assertSelected(t, got, "./...")
		})
	}
}
