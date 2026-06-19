// FolderCast — 実行フォルダ直下のファイルを HTTP で配信するシングルバイナリツール。
// 社内などプライベートネットワーク上でのサーバ間ファイル転送を簡略化する。
//
//   - ダウンロード専用（アップロードなし）
//   - 認証なし（同一ネットワーク内向け）
//   - 実行フォルダ直下のファイルのみ配信（サブフォルダは辿らない）
//   - 実行中の自分自身（exe）は一覧・取得から除外
//
// 受信側はブラウザ / curl / wget / Invoke-WebRequest で取得できる。
package main

import (
	"flag"
	"fmt"
	"html"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

func main() {
	port := flag.Int("port", 8080, "待ち受けポート")
	dir := flag.String("dir", "", "配信元フォルダ（既定: 実行ファイルのあるフォルダ）")
	flag.Parse()

	// 配信元フォルダの決定。既定は exe のあるフォルダ（Windows のダブルクリック起動でも
	// cwd に依存せず「exe を置いたフォルダ」を確実に配信するため）。
	exePath, err := os.Executable()
	if err != nil {
		log.Fatalf("実行ファイルパスの取得に失敗: %v", err)
	}
	exePath, _ = filepath.EvalSymlinks(exePath) // 取得失敗時は元の値を使う
	selfName := filepath.Base(exePath)

	serveDir := *dir
	if serveDir == "" {
		serveDir = filepath.Dir(exePath)
	}
	serveDir, err = filepath.Abs(serveDir)
	if err != nil {
		log.Fatalf("配信フォルダの解決に失敗: %v", err)
	}
	if fi, err := os.Stat(serveDir); err != nil || !fi.IsDir() {
		log.Fatalf("配信フォルダが存在しないかディレクトリではありません: %s", serveDir)
	}

	srv := &server{dir: serveDir, selfName: selfName}

	mux := http.NewServeMux()
	mux.HandleFunc("/", srv.handleIndex)
	mux.HandleFunc("/files/", srv.handleFile)
	mux.HandleFunc("/list", srv.handleList)

	httpServer := &http.Server{
		Addr:    ":" + strconv.Itoa(*port),
		Handler: mux,
		// WriteTimeout は意図的に未設定（0=無制限）。設定すると大容量ダウンロードが
		// レスポンス完了前に切断されるため。本文転送時間に影響しないものだけ設定する。
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	printStartup(serveDir, selfName, *port)

	if err := httpServer.ListenAndServe(); err != nil {
		log.Fatalf("サーバ起動に失敗: %v", err)
	}
}

type server struct {
	dir      string // 配信元フォルダ（絶対パス）
	selfName string // 自分自身の exe ベース名（一覧・取得から除外）
}

// entry は配信対象ファイル1件。
type entry struct {
	Name string
	Size int64
}

// listFiles は配信元フォルダ直下の通常ファイルを返す。
// ディレクトリ・自分自身・隠しでないが特殊なエントリ（シンボリックリンク等の非通常ファイル）は除外する。
func (s *server) listFiles() ([]entry, error) {
	des, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, err
	}
	var out []entry
	for _, de := range des {
		if de.IsDir() {
			continue // 直下ファイルのみ。サブフォルダは辿らない
		}
		if strings.EqualFold(de.Name(), s.selfName) {
			continue // 実行中の自分自身を除外
		}
		fi, err := de.Info()
		if err != nil || !fi.Mode().IsRegular() {
			continue // 通常ファイルのみ
		}
		out = append(out, entry{Name: de.Name(), Size: fi.Size()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// resolve は要求されたファイル名を検証し、配信元フォルダ直下の通常ファイルの絶対パスを返す。
// パストラバーサル・サブパス・自分自身・非通常ファイルはすべて拒否する。
func (s *server) resolve(name string) (string, bool) {
	// filepath.Base でディレクトリ成分を除去（"../" や "a/b" を弾く一次防御）。
	clean := filepath.Base(name)
	if clean != name || clean == "." || clean == ".." || clean == "" {
		return "", false
	}
	if strings.ContainsAny(name, `/\`) || strings.ContainsRune(name, 0) {
		return "", false
	}
	if strings.EqualFold(clean, s.selfName) {
		return "", false
	}
	full := filepath.Join(s.dir, clean)
	// 解決後のパスが配信元フォルダ直下にあることを最終確認（二重防御）。
	if filepath.Dir(full) != s.dir {
		return "", false
	}
	fi, err := os.Stat(full)
	if err != nil || !fi.Mode().IsRegular() {
		return "", false
	}
	return full, true
}

func (s *server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	files, err := s.listFiles()
	if err != nil {
		http.Error(w, "フォルダの読み取りに失敗しました", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	var b strings.Builder
	b.WriteString("<!doctype html><html lang=\"ja\"><head><meta charset=\"utf-8\">")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width,initial-scale=1\">")
	b.WriteString("<title>FolderCast</title>")
	b.WriteString("<style>body{font-family:system-ui,sans-serif;margin:2rem;max-width:60rem}" +
		"h1{font-size:1.2rem}table{border-collapse:collapse;width:100%}" +
		"th,td{text-align:left;padding:.4rem .8rem;border-bottom:1px solid #ddd}" +
		"td.size{text-align:right;white-space:nowrap;color:#555}" +
		"a{text-decoration:none}a:hover{text-decoration:underline}" +
		".empty{color:#888}</style></head><body>")
	fmt.Fprintf(&b, "<h1>%s</h1>", html.EscapeString(s.dir))
	if len(files) == 0 {
		b.WriteString("<p class=\"empty\">配信できるファイルがありません。</p>")
	} else {
		b.WriteString("<table><thead><tr><th>ファイル名</th><th class=\"size\">サイズ</th></tr></thead><tbody>")
		for _, f := range files {
			esc := html.EscapeString(f.Name)
			fmt.Fprintf(&b, "<tr><td><a href=\"/files/%s\">%s</a></td><td class=\"size\">%s</td></tr>",
				urlPathEscape(f.Name), esc, humanSize(f.Size))
		}
		b.WriteString("</tbody></table>")
	}
	b.WriteString("</body></html>")
	_, _ = w.Write([]byte(b.String()))
}

func (s *server) handleFile(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/files/")
	full, ok := s.resolve(name)
	if !ok {
		http.NotFound(w, r)
		return
	}
	// ブラウザで表示せずダウンロードさせる。RFC 5987 形式で日本語ファイル名にも対応。
	base := filepath.Base(full)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"; filename*=UTF-8''%s",
		sanitizeASCII(base), urlPathEscape(base)))
	// http.ServeFile がストリーミング送出・Range（途中再開）・大容量を安全に処理する。
	http.ServeFile(w, r, full)
}

func (s *server) handleList(w http.ResponseWriter, r *http.Request) {
	files, err := s.listFiles()
	if err != nil {
		http.Error(w, "フォルダの読み取りに失敗しました", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	for _, f := range files {
		fmt.Fprintln(w, f.Name)
	}
}

// printStartup は配信元フォルダ、相手に渡せるアクセス URL（自ホストの IPv4 ごと）、
// および受信側向けの使い方メモを表示する。
func printStartup(dir, selfName string, port int) {
	fmt.Println("FolderCast — フォルダ内ファイル配信")
	fmt.Printf("  配信フォルダ : %s\n", dir)
	fmt.Printf("  除外(自分)   : %s\n", selfName)
	fmt.Println("  アクセス URL :")
	urls := accessURLs(port)
	if len(urls) == 0 {
		urls = []string{fmt.Sprintf("http://localhost:%d/", port)}
	}
	for _, u := range urls {
		fmt.Printf("    %s\n", u)
	}

	// 受信側向けの使い方メモ。代表 URL を埋め込んでコピペで使える例にする。
	base := urls[0] // 末尾は "/" 付き
	fmt.Println()
	fmt.Println("  ── 受信側の使い方 ──")
	fmt.Printf("  ブラウザ     : 上記 URL を開いてファイルをクリック\n")
	fmt.Printf("  curl         : curl -O %sfiles/<ファイル名>\n", base)
	fmt.Printf("  （途中再開）  : curl -C - -O %sfiles/<ファイル名>\n", base)
	fmt.Printf("  PowerShell   : Invoke-WebRequest %sfiles/<名> -OutFile <名>\n", base)
	fmt.Printf("  一覧だけ取得  : curl -s %slist\n", base)
	fmt.Println()
	fmt.Println("  停止する場合は Ctrl+C")
}

// accessURLs は非ループバックの IPv4 アドレスから http URL を組み立てて返す。
func accessURLs(port int) []string {
	var urls []string
	ifaces, err := net.Interfaces()
	if err != nil {
		return urls
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipNet.IP.To4()
			if ip4 == nil || ip4.IsLoopback() {
				continue
			}
			urls = append(urls, fmt.Sprintf("http://%s:%d/", ip4.String(), port))
		}
	}
	sort.Strings(urls)
	return urls
}

// urlPathEscape は URL のパスセグメントとして安全な形にエスケープする。
func urlPathEscape(s string) string {
	return url.PathEscape(s)
}

// humanSize はバイト数を人が読みやすい単位に整形する。
func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for x := n / unit; x >= unit; x /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

// sanitizeASCII は Content-Disposition の filename（ASCII フォールバック）用に
// 非 ASCII・制御文字・ダブルクォートを除去/置換する。
func sanitizeASCII(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r < 0x20 || r > 0x7e || r == '"' || r == '\\' {
			b.WriteByte('_')
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
