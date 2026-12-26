package detail

import (
	"os"
	"testing"
	"time"
)

// TestMain sets the local time zone of the package to UTC+1, so a drawn time
// is the same on every machine and differs from the UTC of the store.
func TestMain(m *testing.M) {
	time.Local = time.FixedZone("UTC+1", 60*60)
	os.Exit(m.Run())
}
