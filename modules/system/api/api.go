// Package api is the public surface of the system module: the types other
// modules and transports may use. Everything else in the module is internal.
package api

// Status of one check.
type Status string

const (
	StatusOK      Status = "ok"      // present and working
	StatusMissing Status = "missing" // not installed / not configured
	StatusError   Status = "error"   // present but failing
)

// Check is the result of checking one requirement.
type Check struct {
	Name     string `json:"name" jsonschema:"what was checked, e.g. ffmpeg"`
	Purpose  string `json:"purpose" jsonschema:"what Cutline needs it for"`
	Required bool   `json:"required" jsonschema:"true when Cutline cannot edit without it"`
	Status   Status `json:"status" jsonschema:"ok, missing or error"`
	Version  string `json:"version,omitempty" jsonschema:"detected version, when known"`
	Path     string `json:"path,omitempty" jsonschema:"where it was found"`
	Detail   string `json:"detail,omitempty" jsonschema:"what went wrong"`
	Fix      string `json:"fix,omitempty" jsonschema:"how to fix it on this computer"`
}

// Report is the result of the doctor operation.
type Report struct {
	OK       bool    `json:"ok" jsonschema:"true when every required check passed"`
	Platform string  `json:"platform" jsonschema:"operating system and CPU, e.g. darwin/arm64"`
	Checks   []Check `json:"checks"`
}
