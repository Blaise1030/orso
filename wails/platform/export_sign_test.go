package platform

import "time"

// SetSignTimeout shortens how long a commit waits for the signer; the returned func restores it.
func SetSignTimeout(d time.Duration) func() {
	old := signTimeout
	signTimeout = d
	return func() { signTimeout = old }
}
