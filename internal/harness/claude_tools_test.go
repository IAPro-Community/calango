package harness

import (
	"bytes"
	"errors"
	"github.com/IAPro-Community/IAPro-SDK/providers"
	"testing"
)

type guardRecorder struct{ bytes.Buffer }

func (*guardRecorder) Finish() (providers.RunResult, error) { return providers.RunResult{}, nil }

func TestGuardInitBound(t *testing.T) {
	init := []byte("{\"type\":\"system\",\"subtype\":\"init\",\"tools\":[],\"mcp_servers\":[]}\n")
	startup := bytes.Repeat([]byte("{\"type\":\"system\",\"subtype\":\"startup\"}\n"), 32)
	for _, step := range []int{301, maxInitBytes * 3} {
		for _, extra := range []int{0, 1} {
			pad := bytes.Repeat([]byte(" "), maxInitBytes-len(init)-len(startup)+extra)
			input := bytes.Join([][]byte{startup, pad, init, bytes.Repeat([]byte("z"), maxInitBytes+4)}, nil)
			rec := new(guardRecorder)
			g := &toolGuard{Decoder: rec}
			var err error
			for offset := 0; offset < len(input); offset += step {
				p := input[offset:min(offset+step, len(input))]
				_, err = g.Write(p)
				if err != nil {
					break
				}
			}
			if extra == 0 {
				if err != nil || !bytes.Equal(rec.Bytes(), input) {
					t.Fatalf("step=%d: valid stream changed: %v", step, err)
				}
			} else if !errors.Is(err, ErrUnexpectedTools) || rec.Len() != 0 {
				t.Fatalf("step=%d: over-limit prefix accepted: %v", step, err)
			}
		}
	}
}
func TestGuardIncompleteInit(t *testing.T) {
	for _, p := range []string{"", "{}\n", "{\"type\":\"system\",\"subtype\":\"init\""} {
		rec := new(guardRecorder)
		g := &toolGuard{Decoder: rec}
		_, _ = g.Write([]byte(p))
		if _, err := g.Finish(); !errors.Is(err, ErrUnexpectedTools) || rec.Len() != 0 {
			t.Fatalf("incomplete stream: %v", err)
		}
	}
}
