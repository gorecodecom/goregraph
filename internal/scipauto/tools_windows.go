package scipauto

import (
	"os"
	"os/exec"
)

// trustedOwner always passes: Windows access control lists are not evaluated.
func trustedOwner(os.FileInfo) bool { return true }

func configureProcess(_ *exec.Cmd) {}
