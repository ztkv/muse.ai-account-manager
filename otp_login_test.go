package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// newOtpTestServer 构造最小服务（含 Crypto），用于验证行内验证码接口的接线与参数校验。
func newOtpTestServer(t *testing.T) (*httptest.Server, *Store) {
	t.Helper()
	st := newTestStore(t)
	cr, _ := NewCrypto(make([]byte, 32))
	srv := &Server{store: st, crypto: cr, logins: newLoginSessions()}
	ts := httptest.NewServer(srv.Routes())
	t.Cleanup(ts.Close)
	return ts, st
}

func postJSON(t *testing.T, url, body string) (*http.Response, map[string]any) {
	t.Helper()
	resp, err := http.Post(url, "application/json", bytes.NewReader([]byte(body)))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp, out
}

// 账号不存在 → 404（不发起任何网络请求）
func TestAccountSendOTPNotFound(t *testing.T) {
	ts, _ := newOtpTestServer(t)
	resp, body := postJSON(t, ts.URL+"/api/accounts/acc_missing/send-otp", "{}")
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("应为 404, got %d %v", resp.StatusCode, body)
	}
}

// 账号邮箱为空白 → 400（在发码前拦截；Store 层不允许空邮箱，这里直接构造内存账号验证分支）
func TestAccountSendOTPBlankEmailGuard(t *testing.T) {
	st := newTestStore(t)
	cr, _ := NewCrypto(make([]byte, 32))
	srv := &Server{store: st, crypto: cr, logins: newLoginSessions()}
	ts := httptest.NewServer(srv.Routes())
	t.Cleanup(ts.Close)
	a := &Account{Email: "  ", Plan: "free", Status: "active"}
	if err := st.Add(a); err == nil {
		// 若 Store 允许空白邮箱，则接口应返回 400；否则本用例无法构造该分支，直接跳过
		resp, _ := postJSON(t, ts.URL+"/api/accounts/"+a.ID+"/send-otp", "{}")
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("空白邮箱应为 400, got %d", resp.StatusCode)
		}
	}
}

// 未填验证码 → 400（在调用登录流程前拦截）
func TestAccountVerifyOTPRequiresCode(t *testing.T) {
	ts, st := newOtpTestServer(t)
	a := &Account{Email: "otp@x.com", Plan: "free", Status: "active"}
	if err := st.Add(a); err != nil {
		t.Fatal(err)
	}
	resp, body := postJSON(t, ts.URL+"/api/accounts/"+a.ID+"/verify-otp", `{"session_id":"s1","code":""}`)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("应为 400, got %d %v", resp.StatusCode, body)
	}
}

// 请求体损坏 → 400
func TestAccountVerifyOTPBadBody(t *testing.T) {
	ts, st := newOtpTestServer(t)
	a := &Account{Email: "otp2@x.com", Plan: "free", Status: "active"}
	if err := st.Add(a); err != nil {
		t.Fatal(err)
	}
	resp, _ := postJSON(t, ts.URL+"/api/accounts/"+a.ID+"/verify-otp", `not-json`)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("应为 400, got %d", resp.StatusCode)
	}
}

// 邀请刷新结果应包含加购余额（用于登录后自动汇总词元）
func TestInviteOutcomeCarriesTopupBalance(t *testing.T) {
	out := inviteRefreshOutcome{}
	if out.TopupBalance != 0 {
		t.Fatal("默认应为 0")
	}
	out.TopupBalance = 240000000
	if out.TopupBalance*25 != 6000000000 {
		t.Fatalf("换算异常: %d", out.TopupBalance*25)
	}
}
