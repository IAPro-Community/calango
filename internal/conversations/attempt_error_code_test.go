package conversations

import (
	"errors"
	"fmt"
	"testing"

	"calango/internal/harness"
)

func TestAttemptErrorCodeDistinguishesMissingCodexCLI(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{"missing CLI", fmt.Errorf("%w: /fixture/nonexistent/codex", harness.ErrNotInstalled), "harness_not_installed"},
		{"signed out", harness.ErrSignedOut, "harness_signed_out"},
		{"auth after dispatch", harness.ErrAuthAfterDispatch, "harness_signed_out"},
		{"other provider", errors.New("fixture failure"), "provider_error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := attemptErrorCode(tc.err); got != tc.want {
				t.Errorf("attemptErrorCode = %q, want %q", got, tc.want)
			}
		})
	}
}
