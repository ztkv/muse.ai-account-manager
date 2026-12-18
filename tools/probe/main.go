// probe — muse.ai 接口探测工具（走 SOCKS5 代理）。
// 用法:
//   probe fetch <url...>        批量 GET：打印状态，从 HTML/JS 提取 JS 文件与 /api/ 端点
//   probe get   <url>           GET 单个 URL，打印响应体
//   probe post  <url> <json>    POST JSON，打印状态与响应体
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"
)

var (
	jsURLRe = regexp.MustCompile(`(?:src|href)=["']([^"']+\.js)["']`)
	apiRe   = regexp.MustCompile(`["'](/(?:api|hatch)/[A-Za-z0-9_\-./]+)["']`)
)

const ua = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36"

func newClient() *http.Client {
	proxy := os.Getenv("PROBE_PROXY")
	if proxy == "" {
		proxy = "socks5://127.0.0.1:10808"
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	u, err := url.Parse(proxy)
	if err != nil {
		panic(err)
	}
	transport.Proxy = http.ProxyURL(u)
	return &http.Client{Timeout: 60 * time.Second, Transport: transport}
}

func main() {
	if len(os.Args) < 3 {
		fmt.Println("用法: probe <fetch|get|post> <url...> [json-body]")
		os.Exit(2)
	}
	mode, args := os.Args[1], os.Args[2:]
	client := newClient()
	switch mode {
	case "fetch":
		apis, js := map[string]bool{}, map[string]bool{}
		for _, target := range args {
			body, status, ctype, err := do(client, "GET", target, nil)
			if err != nil {
				fmt.Printf("ERR  %s: %v\n", target, err)
				continue
			}
			fmt.Printf("OK   %s -> %d %s (%d B)\n", target, status, ctype, len(body))
			for _, m := range apiRe.FindAllSubmatch(body, -1) {
				apis[string(m[1])] = true
			}
			if strings.Contains(ctype, "html") {
				for _, m := range jsURLRe.FindAllSubmatch(body, -1) {
					src := string(m[1])
					if strings.HasPrefix(src, "/") {
						src = "https://muse.ai" + src
					}
					if strings.HasPrefix(src, "http") {
						js[src] = true
					}
				}
			}
		}
		if len(js) > 0 {
			fmt.Println("\n==JS==")
			for _, f := range keys(js) {
				fmt.Println(f)
			}
		}
		if len(apis) > 0 {
			fmt.Println("\n==API==")
			for _, a := range keys(apis) {
				fmt.Println(a)
			}
		}
	case "get":
		for _, target := range args {
			body, status, ctype, err := do(client, "GET", target, nil)
			if err != nil {
				fmt.Printf("ERR  %s: %v\n", target, err)
				continue
			}
			fmt.Printf("== %s -> HTTP %d %s\n%s\n", target, status, ctype, snippet(body))
		}
	case "post":
		if len(args) < 1 {
			fmt.Println("post 需要 url")
			os.Exit(2)
		}
		target := args[0]
		payload := "{}"
		if len(args) > 1 {
			payload = args[1]
		}
		body, status, ctype, err := do(client, "POST", target, []byte(payload))
		if err != nil {
			fmt.Printf("ERR  %s: %v\n", target, err)
			return
		}
		fmt.Printf("== POST %s\n   body: %s\n   -> HTTP %d %s\n%s\n", target, payload, status, ctype, string(body))
	case "save":
		// save <outdir> <url...>：下载 JS/资源到目录（PROBE_COOKIE 环境变量可带 Cookie）
		if len(args) < 2 {
			fmt.Println("save 需要 outdir url...")
			os.Exit(2)
		}
		cookieEnv := strings.TrimSpace(os.Getenv("PROBE_COOKIE"))
		outdir := args[0]
		_ = os.MkdirAll(outdir, 0o755)
		for _, target := range args[1:] {
			name := strings.Map(func(r rune) rune {
				if r == '/' || r == ':' || r == '?' || r == '&' {
					return '_'
				}
				return r
			}, strings.TrimPrefix(strings.TrimPrefix(target, "https://"), "http://"))
			if len(name) > 120 {
				name = name[len(name)-120:]
			}
			body, status, _, err := doWithCookie(client, "GET", target, cookieEnv)
			if err != nil {
				fmt.Printf("ERR  %s: %v\n", target, err)
				continue
			}
			dst := outdir + string(os.PathSeparator) + name
			if err := os.WriteFile(dst, body, 0o644); err != nil {
				fmt.Printf("ERR  write %s: %v\n", dst, err)
				continue
			}
			fmt.Printf("SAVED %s -> %s (%d B, HTTP %d)\n", target, name, len(body), status)
		}
	case "actions":
		// actions <url...> [cookie文件]：从页面 JS 分包提取 Next.js Server Action ID
		cookieFile := ""
		var urls []string
		for _, a := range args {
			if strings.HasSuffix(a, ".txt") || strings.HasSuffix(a, ".tmp") {
				cookieFile = a
			} else {
				urls = append(urls, a)
			}
		}
		cookieVal := ""
		if cookieFile != "" {
			if cb, err := os.ReadFile(cookieFile); err == nil {
				cookieVal = strings.TrimSpace(string(cb))
			}
		}
		for _, target := range urls {
			body, status, _, err := doWithCookie(client, "GET", target, cookieVal)
			if err != nil {
				fmt.Printf("ERR  %s: %v\n", target, err)
				continue
			}
			fmt.Printf("OK   %s -> %d (%d B)\n", target, status, len(body))
			chunks := map[string]bool{}
			for _, m := range jsURLRe.FindAllSubmatch(body, -1) {
				src := string(m[1])
				if strings.HasPrefix(src, "/") {
					src = "https://muse.ai" + src
				}
				if strings.HasPrefix(src, "http") && strings.HasSuffix(src, ".js") {
					chunks[src] = true
				}
			}
			for _, m := range regexp.MustCompile(`(/_next/static/[^"'\\ ]+\.js)`).FindAllSubmatch(body, -1) {
				chunks["https://muse.ai"+string(m[1])] = true
			}
			fmt.Printf("CHUNKS_FOUND: %d\n", len(chunks))
			for _, cu := range keys(chunks) {
				fmt.Printf("CHUNK_URL: %s\n", cu)
			}
			refRe := regexp.MustCompile(`createServerReference\("([0-9a-f]{40,48})"([^)]{0,300})\)`)
			nameRe := regexp.MustCompile(`"([A-Za-z0-9_$]{2,80})"\s*$`)
			seen := map[string]bool{}
			for i, ch := range keys(chunks) {
				if i >= 100 {
					break
				}
				js, _, _, err := doWithCookie(client, "GET", ch, cookieVal)
				if err != nil {
					continue
				}
				for _, m := range refRe.FindAllSubmatch(js, -1) {
					id := string(m[1])
					if seen[id] {
						continue
					}
					seen[id] = true
					name := ""
					if nm := nameRe.FindSubmatch(bytes.TrimSpace(m[2])); nm != nil {
						name = string(nm[1])
					}
					fmt.Printf("ACTION %s name=%q chunk=%s\n", id, name, ch)
				}
				low := strings.ToLower(string(js))
				if idx := strings.Index(low, "subscription"); idx >= 0 {
					s := idx - 2000
					if s < 0 {
						s = 0
					}
					e := idx + 2000
					if e > len(js) {
						e = len(js)
					}
					for _, id := range regexp.MustCompile(`[0-9a-f]{40,48}`).FindAllString(string(js[s:e]), -1) {
						if !seen[id] {
							seen[id] = true
							fmt.Printf("ACTION %s name=%q chunk=%s\n", id, "(near-subscription)", ch)
						}
					}
				}
			}
		}
	case "subtest":
		// subtest <cookie文件> <action-id>：带 Next 头测试订阅 Server Action
		if len(args) < 2 {
			fmt.Println("subtest 需要 cookie文件 和 action-id")
			os.Exit(2)
		}
		cb, err := os.ReadFile(args[0])
		if err != nil {
			fmt.Println("读 cookie 文件失败:", err)
			os.Exit(2)
		}
		fmt.Println(subtestAction(client, strings.TrimSpace(string(cb)), args[1]))
	case "harvest":
		// harvest <url> <outdir>：带 Cookie 抓页面并下载其引用的全部 /_next/static 分包
		if len(args) < 2 {
			fmt.Println("harvest 需要 url 和 outdir")
			os.Exit(2)
		}
		target, outdir := args[0], args[1]
		cookieVal := strings.TrimSpace(os.Getenv("PROBE_COOKIE"))
		_ = os.MkdirAll(outdir, 0o755)
		body, status, _, err := doWithCookie(client, "GET", target, cookieVal)
		if err != nil {
			fmt.Printf("ERR %s: %v\n", target, err)
			os.Exit(1)
		}
		_ = os.WriteFile(outdir+string(os.PathSeparator)+"page.html", body, 0o644)
		redirected := ""
		fmt.Printf("PAGE %s -> HTTP %d (%d B)\n", target, status, len(body))
		_ = redirected
		chunks := map[string]bool{}
		for _, m := range jsURLRe.FindAllSubmatch(body, -1) {
			src := string(m[1])
			if strings.HasPrefix(src, "/") {
				src = "https://muse.ai" + src
			}
			if strings.HasPrefix(src, "http") && strings.Contains(src, "/_next/static/") {
				chunks[src] = true
			}
		}
		for _, m := range regexp.MustCompile(`(/_next/static/[^"'\\ )]+)`).FindAllSubmatch(body, -1) {
			chunks["https://muse.ai"+string(m[1])] = true
		}
		fmt.Printf("CHUNKS_FOUND: %d\n", len(chunks))
		okc, skipc := 0, 0
		for _, cu := range keys(chunks) {
			name := strings.Map(func(r rune) rune {
				if r == '/' || r == ':' || r == '?' || r == '&' || r == '=' {
					return '_'
				}
				return r
			}, strings.TrimPrefix(strings.TrimPrefix(cu, "https://"), "http://"))
			if len(name) > 150 {
				name = name[len(name)-150:]
			}
			if !strings.HasSuffix(name, ".js") {
				name += ".js"
			}
			dst := outdir + string(os.PathSeparator) + name
			if fi, err := os.Stat(dst); err == nil && fi.Size() > 0 {
				skipc++
				continue
			}
			js, st, _, err := doWithCookie(client, "GET", cu, cookieVal)
			if err != nil {
				fmt.Printf("ERR %s: %v\n", cu, err)
				continue
			}
			_ = os.WriteFile(dst, js, 0o644)
			if st == http.StatusOK && len(js) > 0 {
				okc++
			}
		}
		fmt.Printf("DOWNLOADED: %d SKIPPED: %d\n", okc, skipc)
	case "rsc":
		// rsc <url> [cookie文件] [savedir]：以 RSC 请求头抓取 flight 流，提取分包与 action ID
		if len(args) < 1 {
			fmt.Println("rsc 需要 url")
			os.Exit(2)
		}
		target := args[0]
		cookieVal := ""
		savedir := ""
		if len(args) > 1 {
			if cb, err := os.ReadFile(args[1]); err == nil {
				cookieVal = strings.TrimSpace(string(cb))
			}
		}
		if len(args) > 2 {
			savedir = args[2]
			_ = os.MkdirAll(savedir, 0o755)
		}
		req, err := http.NewRequest("GET", target, nil)
		if err != nil {
			fmt.Println("ERR:", err)
			os.Exit(1)
		}
		req.Header.Set("User-Agent", ua)
		req.Header.Set("Accept", "text/x-component")
		req.Header.Set("RSC", "1")
		req.Header.Set("Next-Router-State-Tree", nextStateTree)
		req.Header.Set("Referer", "https://muse.ai/")
		if cookieVal != "" {
			req.Header.Set("Cookie", cookieVal)
		}
		resp, err := client.Do(req)
		if err != nil {
			fmt.Println("ERR:", err)
			os.Exit(1)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		fmt.Printf("RSC %s -> HTTP %d ctype=%s len=%d final=%s\n", target, resp.StatusCode, resp.Header.Get("Content-Type"), len(body), resp.Request.URL.String())
		if savedir != "" {
			_ = os.WriteFile(savedir+string(os.PathSeparator)+"rsc.txt", body, 0o644)
		}
		txt := string(body)
		refs := map[string]bool{}
		for _, m := range regexp.MustCompile(`/_next/static/[^"'\\ )]+\.js`).FindAllString(txt, -1) {
			refs[m] = true
		}
		fmt.Printf("CHUNK_REFS: %d\n", len(refs))
		for _, r := range keys(refs) {
			fmt.Printf("CHUNK_REF: %s\n", r)
		}
		idRe := regexp.MustCompile(`[0-9a-f]{40,48}`)
		ids := map[string]bool{}
		for _, id := range idRe.FindAllString(txt, -1) {
			if ids[id] {
				continue
			}
			ids[id] = true
			idx := strings.Index(txt, id)
			s := idx - 160
			if s < 0 {
				s = 0
			}
			e := idx + len(id) + 160
			if e > len(txt) {
				e = len(txt)
			}
			frag := strings.ReplaceAll(txt[s:e], "\n", "\\n")
			fmt.Printf("HEXID %s :: %s\n", id, frag)
		}
		if strings.Contains(txt, "topupBalance") || strings.Contains(txt, "subscriptionType") {
			fmt.Println("HAS_SUB_FIELDS: yes")
		}
	case "gwa":
		// gwa <html文件(含authToken)> <url...>：从页面里提取 authToken，带 Bearer 访问网关 HTTP 接口
		if len(args) < 2 {
			fmt.Println("gwa 需要 html文件 url...")
			os.Exit(2)
		}
		hb, err := os.ReadFile(args[0])
		if err != nil {
			fmt.Println("读文件失败:", err)
			os.Exit(2)
		}
		m := regexp.MustCompile(`"authToken"\s*:\s*"([^"]+)"`).FindSubmatch(hb)
		if m == nil {
			fmt.Println("未找到 authToken")
			os.Exit(2)
		}
		tok := string(m[1])
		fmt.Printf("TOKEN_LEN=%d\n", len(tok))
		for _, target := range args[1:] {
			target = strings.ReplaceAll(target, "{{TOKEN}}", url.QueryEscape(tok))
			req, err := http.NewRequest("GET", target, nil)
			if err != nil {
				fmt.Println("ERR:", err)
				continue
			}
			req.Header.Set("User-Agent", ua)
			req.Header.Set("Accept", "application/json")
			req.Header.Set("Authorization", "Bearer "+tok)
			req.Header.Set("Origin", "https://muse.ai")
			req.Header.Set("Referer", "https://muse.ai/")
			resp, err := client.Do(req)
			if err != nil {
				fmt.Printf("%s NETERR %v\n", target, err)
				continue
			}
			b, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
			resp.Body.Close()
			sum := strings.ReplaceAll(string(b), "\n", " ")
			if len(sum) > 300 {
				sum = sum[:300]
			}
			fmt.Printf("%s -> HTTP %d len=%d %s\n", target, resp.StatusCode, len(b), sum)
		}
	case "peek":
		// peek <cookie文件> <url...>：GET 接口，只打印 JSON 结构键名与数值/布尔值（不输出字符串值，避免泄露标识）
		if len(args) < 2 {
			fmt.Println("peek 需要 cookie文件 url...")
			os.Exit(2)
		}
		cookieVal := ""
		if cb, err := os.ReadFile(args[0]); err == nil {
			cookieVal = strings.TrimSpace(string(cb))
		}
		for _, target := range args[1:] {
			req, err := http.NewRequest("GET", target, nil)
			if err != nil {
				fmt.Println("ERR:", err)
				continue
			}
			req.Header.Set("User-Agent", ua)
			req.Header.Set("Accept", "application/json")
			req.Header.Set("Referer", "https://muse.ai/")
			if cookieVal != "" {
				req.Header.Set("Cookie", cookieVal)
			}
			resp, err := client.Do(req)
			if err != nil {
				fmt.Printf("%s NETERR %v\n", target, err)
				continue
			}
			b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
			resp.Body.Close()
			fmt.Printf("== %s HTTP %d\n", target, resp.StatusCode)
			var v any
			if err := json.Unmarshal(b, &v); err != nil {
				fmt.Printf("   (non-json, %d B)\n", len(b))
				continue
			}
			var walk func(x any, prefix string)
			walk = func(x any, prefix string) {
				switch t := x.(type) {
				case map[string]any:
					keys := make([]string, 0, len(t))
					for k := range t {
						keys = append(keys, k)
					}
					sort.Strings(keys)
					for _, k := range keys {
						walk(t[k], prefix+"."+k)
					}
				case []any:
					fmt.Printf("   %s[]  n=%d\n", prefix, len(t))
					if len(t) > 0 {
						walk(t[0], prefix+"[0]")
					}
				case float64:
					fmt.Printf("   %s = %v\n", prefix, t)
				case bool:
					fmt.Printf("   %s = %v\n", prefix, t)
				case nil:
					fmt.Printf("   %s = null\n", prefix)
				case string:
					flag := ""
					if t == "" {
						flag = "(empty)"
					}
					fmt.Printf("   %s <string %d>%s\n", prefix, len(t), flag)
				default:
					fmt.Printf("   %s <%T>\n", prefix, x)
				}
			}
			walk(v, "")
		}
	case "trpc":
		// trpc <cookie文件> <path...>：探测 tRPC GET 过程是否存在（只打印状态与短摘要）
		if len(args) < 2 {
			fmt.Println("trpc 需要 cookie文件 path...")
			os.Exit(2)
		}
		cookieVal := ""
		if cb, err := os.ReadFile(args[0]); err == nil {
			cookieVal = strings.TrimSpace(string(cb))
		}
		for _, p := range args[1:] {
			u := "https://muse.ai/api/hatch/trpc/" + p
			req, err := http.NewRequest("GET", u, nil)
			if err != nil {
				fmt.Println("ERR:", err)
				continue
			}
			req.Header.Set("User-Agent", ua)
			req.Header.Set("Accept", "application/json")
			req.Header.Set("Referer", "https://muse.ai/")
			if cookieVal != "" {
				req.Header.Set("Cookie", cookieVal)
			}
			resp, err := client.Do(req)
			if err != nil {
				fmt.Printf("%-34s NETERR %v\n", p, err)
				continue
			}
			b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
			resp.Body.Close()
			sum := strings.ReplaceAll(string(b), "\n", " ")
			if len(sum) > 260 {
				sum = sum[:260]
			}
			fmt.Printf("%-34s HTTP %d %s\n", p, resp.StatusCode, sum)
		}
	case "serve":
		// serve <cookie文件> [端口]：本地回环一次性投递 Cookie（供浏览器上下文注入，避免明文出现在命令行）
		if len(args) < 1 {
			fmt.Println("serve 需要 cookie文件 [端口]")
			os.Exit(2)
		}
		port := "8799"
		if len(args) > 1 {
			port = args[1]
		}
		cb, err := os.ReadFile(args[0])
		if err != nil {
			fmt.Println("读 cookie 文件失败:", err)
			os.Exit(2)
		}
		val := strings.TrimSpace(string(cb))
		mux := http.NewServeMux()
		mux.HandleFunc("/cookie", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = w.Write([]byte(val))
		})
		fmt.Println("READY http://127.0.0.1:" + port + "/cookie len=" + fmt.Sprint(len(val)))
		if err := http.ListenAndServe("127.0.0.1:"+port, mux); err != nil {
			fmt.Println("serve error:", err)
			os.Exit(1)
		}
	case "paths":
		// paths <dir>：汇总目录内 js 里出现的 /api/ 路径字面量
		if len(args) < 1 {
			fmt.Println("paths 需要目录")
			os.Exit(2)
		}
		ents, err := os.ReadDir(args[0])
		if err != nil {
			fmt.Println("读目录失败:", err)
			os.Exit(2)
		}
		found := map[string]int{}
		pre := regexp.MustCompile(`["'` + "`" + `"](/(?:api|hatch)/[A-Za-z0-9_\-./?=&${}]{0,80})`)
		for _, e := range ents {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".js") {
				continue
			}
			b, err := os.ReadFile(args[0] + string(os.PathSeparator) + e.Name())
			if err != nil {
				continue
			}
			for _, m := range pre.FindAllSubmatch(b, -1) {
				found[string(m[1])]++
			}
		}
		list := make([]string, 0, len(found))
		for k := range found {
			list = append(list, k)
		}
		sort.Strings(list)
		for _, k := range list {
			fmt.Printf("%s  x%d\n", k, found[k])
		}
		fmt.Printf("TOTAL=%d\n", len(list))
	case "ctx":
		// ctx <dir> <keyword> [radius]：打印关键词上下文片段（默认 600 字符）
		if len(args) < 2 {
			fmt.Println("ctx 需要 目录 关键词 [半径]")
			os.Exit(2)
		}
		dir, kw := args[0], args[1]
		radius := 600
		if len(args) > 2 {
			fmt.Sscanf(args[2], "%d", &radius)
		}
		ents, err := os.ReadDir(dir)
		if err != nil {
			fmt.Println("读目录失败:", err)
			os.Exit(2)
		}
		hits := 0
		for _, e := range ents {
			if e.IsDir() {
				continue
			}
			b, err := os.ReadFile(dir + string(os.PathSeparator) + e.Name())
			if err != nil {
				continue
			}
			txt := string(b)
			lowTxt := strings.ToLower(txt)
			lowKw := strings.ToLower(kw)
			cnt := strings.Count(lowTxt, lowKw)
			if cnt == 0 {
				continue
			}
			hits++
			fmt.Printf("\n===== FILE=%s count=%d size=%d\n", e.Name(), cnt, len(txt))
			pos := 0
			for i := 0; i < cnt && i < 6; i++ {
				idx := strings.Index(lowTxt[pos:], lowKw)
				if idx < 0 {
					break
				}
				idx += pos
				s := idx - radius
				if s < 0 {
					s = 0
				}
				en := idx + len(kw) + radius
				if en > len(txt) {
					en = len(txt)
				}
				frag := txt[s:en]
				frag = strings.ReplaceAll(frag, "\n", "\\n")
				if len(frag) > 1800 {
					frag = frag[:1800] + "…"
				}
				fmt.Printf("--- offset=%d\n%s\n", idx, frag)
				pos = idx + len(kw)
			}
		}
		fmt.Printf("\nTOTAL_FILES_WITH_HITS=%d\n", hits)
	case "grepactions":
		// grepactions <dir> [keyword]：从已下载 js 中提取 createServerReference 的 ID 与名称
		if len(args) < 1 {
			fmt.Println("grepactions 需要目录")
			os.Exit(2)
		}
		kw := ""
		if len(args) > 1 {
			kw = strings.ToLower(args[1])
		}
		dir := args[0]
		ents, err := os.ReadDir(dir)
		if err != nil {
			fmt.Println("读目录失败:", err)
			os.Exit(2)
		}
		fmt.Printf("DIR=%s entries=%d\n", dir, len(ents))
		actionRe := regexp.MustCompile(`createServerReference\)\("([0-9a-f]{40,48})"`)
		nameRe := regexp.MustCompile(`"([A-Za-z][A-Za-z0-9_]{2,60})"\)`)
		for _, e := range ents {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".js") {
				continue
			}
			b, err := os.ReadFile(dir + string(os.PathSeparator) + e.Name())
			if err != nil {
				continue
			}
			txt := string(b)
			if kw != "" && !strings.Contains(strings.ToLower(txt), kw) {
				continue
			}
			n := len(actionRe.FindAllStringSubmatchIndex(txt, -1))
			if n > 0 {
				fmt.Printf("FILE=%s matches=%d\n", e.Name(), n)
			}
			for _, m := range actionRe.FindAllStringSubmatchIndex(txt, -1) {
				id := txt[m[2]:m[3]]
				name := "(unnamed)"
				tailEnd := m[1] + 220
				if tailEnd > len(txt) {
					tailEnd = len(txt)
				}
				if nm := nameRe.FindStringSubmatch(txt[m[1]:tailEnd]); nm != nil {
					name = nm[1]
				}
				fmt.Printf("ACTION name=%s id=%s file=%s\n", name, id, e.Name())
			}
			if kw != "" {
				fmt.Printf("KEYWORD_HIT file=%s\n", e.Name())
			}
		}
	default:
		fmt.Println("未知模式:", mode)
		os.Exit(2)
	}
}

func do(c *http.Client, method, target string, payload []byte) ([]byte, int, string, error) {
	var req *http.Request
	var err error
	if payload != nil {
		req, err = http.NewRequest(method, target, bytes.NewReader(payload))
	} else {
		req, err = http.NewRequest(method, target, nil)
	}
	if err != nil {
		return nil, 0, "", err
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	req.Header.Set("Referer", "https://muse.ai/")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "https://muse.ai")
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, 0, "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	return body, resp.StatusCode, resp.Header.Get("Content-Type"), err
}

func snippet(b []byte) string {
	s := string(b)
	if len(s) > 2000 {
		s = s[:2000] + "…(截断)"
	}
	return s
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

const nextStateTree = `%5B%22%22%2C%7B%22children%22%3A%5B%22(authenticated)%22%2C%7B%22children%22%3A%5B%22(shell)%22%2C%7B%22children%22%3A%5B%5B%22path%22%2C%22%22%2C%22oc%22%2Cnull%5D%2C%7B%22children%22%3A%5B%22__PAGE__%22%2C%7B%7D%2Cnull%2Cnull%2C0%5D%7D%2Cnull%2Cnull%2C0%5D%7D%2Cnull%2Cnull%2C0%5D%7D%2Cnull%2Cnull%2C0%5D%7D%2Cnull%2Cnull%2C16%5D`

// doWithCookie 带可选 Cookie 的请求（复用 do 的 UA/Referer 设置）。
func doWithCookie(c *http.Client, method, target, cookie string) ([]byte, int, string, error) {
	var req *http.Request
	var err error
	req, err = http.NewRequest(method, target, nil)
	if err != nil {
		return nil, 0, "", err
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	req.Header.Set("Referer", "https://muse.ai/")
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, 0, "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	return body, resp.StatusCode, resp.Header.Get("Content-Type"), err
}

// subtestAction 用完整 Next 头测试一个 Server Action（订阅查询）。
func subtestAction(c *http.Client, cookie, action string) string {
	payload := `[{"includeAgreement":true}]`
	req, err := http.NewRequest("POST", "https://muse.ai/", strings.NewReader(payload))
	if err != nil {
		return "BUILD_ERROR: " + err.Error()
	}
	h := req.Header
	h.Set("User-Agent", ua)
	h.Set("Cookie", cookie)
	h.Set("Accept", "text/x-component")
	h.Set("Content-Type", "text/plain;charset=UTF-8")
	h.Set("Next-Action", action)
	h.Set("Next-Router-State-Tree", nextStateTree)
	h.Set("Origin", "https://muse.ai")
	h.Set("Referer", "https://muse.ai/")
	h.Set("Accept-Language", "zh-CN,zh;q=0.9")
	h.Set("sec-ch-ua", `"Chromium";v="140", "Google Chrome";v="140", "Not_A Brand";v="24"`)
	h.Set("sec-ch-ua-mobile", "?0")
	h.Set("sec-ch-ua-platform", `"Windows"`)
	h.Set("Sec-Fetch-Dest", "empty")
	h.Set("Sec-Fetch-Mode", "cors")
	h.Set("Sec-Fetch-Site", "same-origin")
	resp, err := c.Do(req)
	if err != nil {
		return "POST_ERROR: " + err.Error()
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	out := string(b)
	var sb strings.Builder
	fmt.Fprintf(&sb, "status: %d len: %d\n", resp.StatusCode, len(out))
	shown := 0
	for _, ln := range strings.Split(out, "\n") {
		if strings.Contains(ln, "subscription") && shown < 3 {
			if len(ln) > 2500 {
				ln = ln[:2500] + "…"
			}
			sb.WriteString("SUB_LINE: " + ln + "\n")
			shown++
		}
	}
	if shown == 0 {
		if len(out) > 600 {
			out = out[:600] + "…"
		}
		sb.WriteString("BODY: " + out)
	}
	return sb.String()
}
