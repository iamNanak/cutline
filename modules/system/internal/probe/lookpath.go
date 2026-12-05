package probe

import "os/exec"

// execLookPath is a variable so tests can fake which programs exist.
var execLookPath = exec.LookPath
