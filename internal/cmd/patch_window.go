package cmd

import (
	"fmt"
	"time"
)

// patchWindowDays mirrors rke2-patcher's 45-day clock. The window ensures users
// only ride between-release CVE rebuilds for a bounded period: once 45 days have
// passed since the running Rancher release was built, the next full release is
// expected to be available and patching is refused until the user upgrades.
const patchWindowDays = 45

// patchWindow describes the eligibility window anchored at a release's build
// (zero) day.
type patchWindow struct {
	ZeroDay  time.Time
	Deadline time.Time
}

// newPatchWindow builds a window starting at the running release's build date.
func newPatchWindow(zeroDay time.Time) patchWindow {
	zeroDay = zeroDay.UTC()
	return patchWindow{
		ZeroDay:  zeroDay,
		Deadline: zeroDay.AddDate(0, 0, patchWindowDays),
	}
}

// includes reports whether an image built at created is still inside the window.
func (w patchWindow) includes(created time.Time) bool {
	return !created.UTC().After(w.Deadline)
}

// validateTarget returns an error if the candidate image was built after the
// patch window closed.
func (w patchWindow) validateTarget(targetTag string, created time.Time) error {
	if w.includes(created) {
		return nil
	}
	return fmt.Errorf(
		"refusing to patch: target %q (built %s) is outside the %d-day window from the running release build date %s; upgrade Rancher to the next release to continue patching",
		targetTag,
		created.UTC().Format("2006-01-02"),
		patchWindowDays,
		w.ZeroDay.Format("2006-01-02"),
	)
}
