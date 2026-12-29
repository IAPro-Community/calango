package api

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"testing"
)

func seedConversations(t *testing.T, h http.Handler, agentName string, titles ...string) []string {
	t.Helper()
	agent := call(t, h, http.MethodPost, "/v1/agents", testToken, `{"name":"`+agentName+`","token_limit_month":1000,`+testChain+`}`)
	expectStatus(t, agent, http.StatusCreated)
	var a struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(agent.Body.Bytes(), &a); err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, len(titles))
	for _, title := range titles {
		rec := call(t, h, http.MethodPost, "/v1/conversations", testToken, `{"agent_id":"`+a.ID+`","title":"`+title+`"}`)
		expectStatus(t, rec, http.StatusCreated)
		var c struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, c.ID)
	}
	return ids
}

// pageThrough follows X-Next-Cursor until the last page and returns the ids in order.
func pageThrough(t *testing.T, h http.Handler, query string, limit int) (ids []string, pages int) {
	t.Helper()
	cursor := ""
	for {
		target := "/v1/conversations?limit=" + strconv.Itoa(limit) + query
		if cursor != "" {
			target += "&cursor=" + url.QueryEscape(cursor)
		}
		rec := call(t, h, http.MethodGet, target, testToken, "")
		expectStatus(t, rec, http.StatusOK)
		var views []conversationResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &views); err != nil {
			t.Fatal(err)
		}
		if len(views) > limit {
			t.Fatalf("page has %d items, limit %d", len(views), limit)
		}
		for _, v := range views {
			ids = append(ids, v.ID)
		}
		pages++
		cursor = rec.Header().Get("X-Next-Cursor")
		if cursor == "" {
			return ids, pages
		}
		if pages > 20 {
			t.Fatal("cursor never ends")
		}
	}
}

func TestConversationListPaginatesWithoutRepeatsAndKeepsUnpagedFormat(t *testing.T) {
	h, _ := newTestEnv(t)
	all := seedConversations(t, h, "Calango", "um", "dois", "tres", "quatro", "cinco")

	// Without limit or cursor: the whole list, as before, with no cursor header.
	rec := call(t, h, http.MethodGet, "/v1/conversations", testToken, "")
	expectStatus(t, rec, http.StatusOK)
	if rec.Header().Get("X-Next-Cursor") != "" {
		t.Fatal("unpaged list must not send a cursor")
	}
	var whole []conversationResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &whole); err != nil || len(whole) != len(all) {
		t.Fatalf("unpaged = %d items, err=%v", len(whole), err)
	}
	wholeIDs := make([]string, 0, len(whole))
	for _, v := range whole {
		wholeIDs = append(wholeIDs, v.ID)
	}

	got, pages := pageThrough(t, h, "", 2)
	if pages != 3 || !slices.Equal(got, wholeIDs) {
		t.Fatalf("paged ids = %v in %d pages, want %v in 3", got, pages, wholeIDs)
	}
	// A full last page has no cursor: 5 items, limit 5 is one page.
	if _, pages := pageThrough(t, h, "", 5); pages != 1 {
		t.Fatalf("limit=5 pages = %d, want 1", pages)
	}
}

func TestConversationListPagesTheSearchByAgentName(t *testing.T) {
	h, _ := newTestEnv(t)
	seedConversations(t, h, "Estrela", "a", "b", "c")
	other := seedConversations(t, h, "Lua", "x")

	ids, pages := pageThrough(t, h, "&q=estrela", 2)
	if len(ids) != 3 || pages != 2 || slices.Contains(ids, other[0]) {
		t.Fatalf("search by agent: ids=%v pages=%d", ids, pages)
	}
	if ids, _ := pageThrough(t, h, "&q=lua", 2); len(ids) != 1 || ids[0] != other[0] {
		t.Fatalf("search by other agent = %v", ids)
	}
}

func TestConversationListRejectsBadLimitAndCursor(t *testing.T) {
	h, _ := newTestEnv(t)
	seedConversations(t, h, "Calango", "um", "dois")
	for _, target := range []string{
		"/v1/conversations?limit=0", "/v1/conversations?limit=-1", "/v1/conversations?limit=201",
		"/v1/conversations?limit=abc", "/v1/conversations?limit=1&cursor=nao-e-cursor",
		"/v1/conversations?cursor=" + url.QueryEscape("MjAyNnx4"),
	} {
		expectStatus(t, call(t, h, http.MethodGet, target, testToken, ""), http.StatusBadRequest)
	}
	// The default page size applies when only a cursor comes.
	first := call(t, h, http.MethodGet, "/v1/conversations?limit=1", testToken, "")
	expectStatus(t, first, http.StatusOK)
	cursor := first.Header().Get("X-Next-Cursor")
	rest := call(t, h, http.MethodGet, "/v1/conversations?cursor="+url.QueryEscape(cursor), testToken, "")
	expectStatus(t, rest, http.StatusOK)
	var views []conversationResponse
	_ = json.Unmarshal(rest.Body.Bytes(), &views)
	if len(views) != 1 {
		t.Fatalf("cursor only = %d items, want 1", len(views))
	}
}

func TestConversationSearchIgnoresAccentsAndCase(t *testing.T) {
	h, _ := newTestEnv(t)
	ids := seedConversations(t, h, "Órion", "Reunião de equipe", "Compras")
	other := seedConversations(t, h, "Lua", "Reunião do Lua")
	want := map[string][]string{
		"reuniao": {ids[0], other[0]}, "REUNIÃO": {ids[0], other[0]}, "reunião": {ids[0], other[0]},
		"orion": ids, "ÓRION": ids,
	}
	for q, expected := range want {
		got, _ := pageThrough(t, h, "&q="+url.QueryEscape(q), 10)
		slices.Sort(got)
		slices.Sort(expected)
		if !slices.Equal(got, expected) {
			t.Fatalf("q=%q returned %v, want %v", q, got, expected)
		}
	}
}
