package conformance

import "testing"

// TestFallbackAllowedCoversContract pins the shared chain rules used by every
// adapter suite. The decision itself belongs to the IAPro-SDK; this test only
// proves the vocabulary maps to it as the host expects.
func TestFallbackAllowedCoversContract(t *testing.T) {
	cases := []struct {
		name string
		ev   Evidence
		want bool
	}{
		{"sucesso não avança", Evidence{Outcome: OutcomeSucceeded}, false},
		{"indisponibilidade antes da saída avança", Evidence{Outcome: OutcomeUnavailable}, true},
		{"falha antes da saída avança", Evidence{Outcome: OutcomeFailedBeforeOutput}, true},
		{"falha depois da saída não avança", Evidence{Outcome: OutcomeFailedAfterOutput, Chunks: 1}, false},
		{"chunk emitido impede avanço", Evidence{Outcome: OutcomeUnavailable, Chunks: 1}, false},
		{"autenticação não avança", Evidence{Outcome: OutcomeAuthFailed}, false},
		{"cancelamento não avança", Evidence{Outcome: OutcomeUnavailable, Canceled: true}, false},
		{"efeitos possíveis não avançam", Evidence{Outcome: OutcomeUnavailable, EffectsPossible: true}, false},
		{"falha antes do despacho avança", Evidence{Outcome: OutcomeFailedBeforeOutput, BeforeDispatch: true}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.ev.FallbackAllowed(); got != tc.want {
				t.Fatalf("FallbackAllowed() = %v, want %v (evidence %+v)", got, tc.want, tc.ev)
			}
		})
	}
}
