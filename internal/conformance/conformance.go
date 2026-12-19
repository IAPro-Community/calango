// Package conformance exposes the shared IAPro-SDK contract to Calango adapter
// tests. It owns no fallback policy or provider outcome implementation.
package conformance

import sdk "github.com/IAPro-Community/IAPro-SDK/providers/conformance"

type Outcome = sdk.Outcome
type Evidence = sdk.Evidence

const (
	OutcomeSucceeded          = sdk.OutcomeSucceeded
	OutcomeFailedBeforeOutput = sdk.OutcomeFailedBeforeOutput
	OutcomeFailedAfterOutput  = sdk.OutcomeFailedAfterOutput
	OutcomeCanceled           = sdk.OutcomeCanceled
	OutcomeAuthFailed         = sdk.OutcomeAuthFailed
	OutcomeUnavailable        = sdk.OutcomeUnavailable
)
