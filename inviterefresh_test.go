package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAggregateInviteRefresh(t *testing.T) {
	outs := []inviteRefreshOutcome{
		{Email: "a@x.com", OK: true, Code: "AAA111"},
		{Email: "b@x.com", OK: true, Code: "BBB222", NewCode: true},
		{Email: "c@x.com", InviteState: "EXHAUSTED", Error: "邀请额度已用尽（invite_state=EXHAUSTED），无可刮开的邀请码"},
		{Email: "d@x.com", OK: false, Error: "触发真人验证（checkpoint）"},
		{Email: "e@x.com", Skipped: true, Error: "未设置登录 Cookie，已跳过"},
	}
	sum := aggregateInviteRefresh(outs)
	if sum.Total != 5 || sum.Refreshed != 2 || sum.Acquired != 1 || sum.Exhausted != 1 || sum.Failed != 1 || sum.Skipped != 1 {
		t.Fatalf("汇总计数错误: %+v", sum)
	}
}

func TestAggregateInviteRefreshEmpty(t *testing.T) {
	if sum := aggregateInviteRefresh(nil); sum.Total != 0 {
		t.Fatalf("空列表应为零值: %+v", sum)
	}
}

// TestFetchInviteAllRoute 端到端：无 Cookie → skipped；密文损坏 → failed；不发起网络请求。
func TestFetchInviteAllRoute(t *testing.T) {
	st := newTestStore(t)
	if err := st.Add(&Account{Email: "nocookie@x.com", Status: "active", Plan: "free"}); err != nil {
		t.Fatal(err)
	}
	if err := st.Add(&Account{Email: "badenc@x.com", Status: "active", Plan: "free", Cookie: "enc:!!!"}); err != nil {
		t.Fatal(err)
	}
	cr, _ := NewCrypto(make([]byte, 32))
	srv := &Server{store: st, crypto: cr}
	ts := httptest.NewServer(srv.Routes())
	defer ts.Close()

	resp, err := http.Post(ts.URL+"/api/accounts/fetch-invite-all", "application/json", bytes.NewReader([]byte("{}")))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("应 200, got %d", resp.StatusCode)
	}
	var body struct {
		OK   bool `json:"ok"`
		Data struct {
			Results []inviteRefreshOutcome `json:"results"`
			Summary inviteRefreshSummary   `json:"summary"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if !body.OK || len(body.Data.Results) != 2 {
		t.Fatalf("应返回 2 条结果: ok=%v n=%d", body.OK, len(body.Data.Results))
	}
	sum := body.Data.Summary
	if sum.Total != 2 || sum.Skipped != 1 || sum.Failed != 1 || sum.Refreshed != 0 {
		t.Fatalf("汇总应为 total=2 skipped=1 failed=1, got %+v", sum)
	}
}

func TestSecurityBlocksCrossOriginAndForgedHost(t *testing.T) {
	st := newTestStore(t)
	if err := st.Add(&Account{Email: "keep@x.com", Status: "active"}); err != nil {
		t.Fatal(err)
	}
	cr, _ := NewCrypto(make([]byte, 32))
	srv := &Server{store: st, crypto: cr}
	ts := httptest.NewServer(srv.Routes())
	defer ts.Close()

	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/import?mode=replace", strings.NewReader(`{"accounts":[]}`))
	req.Header.Set("Content-Type", "text/plain")
	req.Header.Set("Origin", "http://attacker.example")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("跨源请求应被拒绝, got %d", resp.StatusCode)
	}
	if st.Count() != 1 {
		t.Fatal("跨源请求不应修改账号数据")
	}

	req, _ = http.NewRequest(http.MethodGet, ts.URL+"/api/config", nil)
	req.Host = "attacker.example"
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("伪造 Host 应被拒绝, got %d", resp.StatusCode)
	}
}

func TestAuthCookieAndQueryTokenRejected(t *testing.T) {
	st := newTestStore(t)
	cr, _ := NewCrypto(make([]byte, 32))
	srv := &Server{store: st, crypto: cr, token: "secret-token"}
	ts := httptest.NewServer(srv.Routes())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/accounts?token=secret-token")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("URL 令牌应被拒绝, got %d", resp.StatusCode)
	}

	resp, err = http.Post(ts.URL+"/api/login", "application/json", strings.NewReader(`{"token":"secret-token"}`))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("登录应成功, got %d", resp.StatusCode)
	}
	cookies := resp.Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatalf("应下发 HttpOnly SameSite=Strict 会话 Cookie: %+v", cookies)
	}

	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/accounts", nil)
	req.AddCookie(cookies[0])
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("会话 Cookie 应可通过鉴权, got %d", resp.StatusCode)
	}
}

func TestConfigDoesNotExposeProxyCredentials(t *testing.T) {
	st := newTestStore(t)
	if err := st.SaveSettings(Settings{Proxy: "http://user:pass@127.0.0.1:7890"}); err != nil {
		t.Fatal(err)
	}
	cr, _ := NewCrypto(make([]byte, 32))
	srv := &Server{store: st, crypto: cr}
	ts := httptest.NewServer(srv.Routes())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/config")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if strings.Contains(string(body), "user:pass") || strings.Contains(string(body), "127.0.0.1:7890") {
		t.Fatalf("公开配置不应泄露代理地址: %s", body)
	}
	if !strings.Contains(string(body), `"proxy_configured":true`) {
		t.Fatalf("应仅返回代理是否已配置: %s", body)
	}
}

func TestImportEncryptsCookieAndSanitizesID(t *testing.T) {
	st := newTestStore(t)
	cr, _ := NewCrypto(make([]byte, 32))
	srv := &Server{store: st, crypto: cr}
	ts := httptest.NewServer(srv.Routes())
	defer ts.Close()

	payload := `{"version":1,"accounts":[{"id":"audit');window.__xss=1;//","email":"import@x.com","status":"active","cookie":"hatch_sess=secret"}]}`
	resp, err := http.Post(ts.URL+"/api/import?mode=replace", "application/json", strings.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("导入应成功, got %d", resp.StatusCode)
	}
	a := st.List()[0]
	if !validAccountID(a.ID) {
		t.Fatalf("导入 ID 应被清理, got %q", a.ID)
	}
	if !IsEncrypted(a.Cookie) {
		t.Fatalf("Cookie 应加密落盘, got %q", a.Cookie)
	}
	plain, err := cr.Decrypt(a.Cookie)
	if err != nil || plain != "hatch_sess=secret" {
		t.Fatalf("Cookie 解密失败: plain=%q err=%v", plain, err)
	}
}
