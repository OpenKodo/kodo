//go:build windows

package update

import "errors"

func stageBundle(_, _ string) error {
	return errors.New("update: staged app bundle swap is only supported on macOS")
}

// PrepareStagedRelaunch always returns false on Windows, where updates do not
// use a deferred macOS app bundle swap.
func PrepareStagedRelaunch() bool {
	return false
}
