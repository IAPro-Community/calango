package api

import (
	"net/http"
	"testing"
)

func TestConversationMalformedJSONIsNotSuccess(t *testing.T) {
	h := newTestHandler(t)
	for _, request := range []struct{ path, body string }{
		{"/v1/conversations", `{"agent_id":true}`},
		{"/v1/conversations/missing/messages", `{"body":`},
		{"/v1/runs/missing/retry", `{"instructions":5}`},
		{"/v1/runs/missing/steer", `{"guidance":true}`},
	} {
		t.Run(request.path, func(t *testing.T) {
			rec := call(t, h, http.MethodPost, request.path, testToken, request.body)
			expectStatus(t, rec, http.StatusBadRequest)
		})
	}
}
