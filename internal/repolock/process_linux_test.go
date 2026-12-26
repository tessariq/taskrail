package repolock

import "testing"

// A filesystem that nobody checked must not vouch for a hold: a live writer's
// record can look unheld on a FUSE or SMB mount (T-527).
func TestHoldsCountOnlyOnKnownFilesystems(t *testing.T) {
	if !holdsAreVisible(t.TempDir()) {
		t.Error("the temporary directory's filesystem does not count")
	}
	for _, path := range []string{"/proc/self/stat", "/no/such/record"} {
		if holdsAreVisible(path) {
			t.Errorf("a hold at %s counts", path)
		}
	}
}
