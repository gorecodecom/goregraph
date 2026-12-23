package scipauto

import (
	"os"
	"os/exec"
)

// trustedOwner is unused in practice: Windows directories pass trustedToolMode.
func trustedOwner(os.FileInfo) bool { return true }

func configureProcess(_ *exec.Cmd) {}
