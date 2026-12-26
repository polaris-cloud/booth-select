package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Check the target expression as well as the enclosing function. An extra
// os.Remove(photo.Path) in an allowed cache writer must still be flagged.
var mutations = map[string][]string{
	"export.go:export":            {`publish(stage, target)`},
	"platform_windows.go:publish": {`windows.MoveFile(from, to)`},
	"platform_linux.go:publish":   {`unix.Renameat2(unix.AT_FDCWD, from, unix.AT_FDCWD, to, unix.RENAME_NOREPLACE)`},
	"platform_darwin.go:publish":  {`unix.RenamexNp(from, to, unix.RENAME_EXCL)`},
	"main.go:run": {
		`os.MkdirAll(store, 0700)`,
		`os.OpenFile(filepath.Join(store, "instance.lock"), os.O_CREATE|os.O_RDWR, 0600)`,
		`os.WriteFile(record, []byte(s.secret), 0600)`, `os.Remove(record)`,
	},
	"catalog.go:writeJSON":  {`os.CreateTemp(filepath.Dir(path), ".saving-*")`, `os.Remove(temp.Name())`, `os.Rename(temp.Name(), path)`},
	"images.go:image":       {`os.CreateTemp(s.store, ".preview-*")`, `os.Remove(out.Name())`, `os.Rename(out.Name(), cache)`},
	"export.go:stageFor":    {`os.MkdirTemp(parent, ".boothselect-*")`, `os.WriteFile(record, []byte(filepath.Base(stage)), 0600)`},
	"export.go:copyPhoto":   {`out.MkdirAll(filepath.Dir(p.Path), 0700)`, `out.OpenFile(p.Path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)`},
	"export.go:fill":        {`out.Remove(p.Path)`},
	"main.go:proof":         {`h.Write([]byte(challenge))`},
	"main.go:handler":       {`io.WriteString(w, proof(s.secret, r.PathValue("challenge")))`},
	"catalog.go:save":              {`writeJSON(a.record, next)`},
	"settings.go:configure":        {`writeJSON(filepath.Join(s.store, "settings.json"), cfg)`},
	"updates.go:stageUpdate":       {`os.CreateTemp(filepath.Dir(exePath), ".boothselect-update-*")`, `os.Remove(tmpPath)`},
	"updates.go:replaceExecutable": {`os.Remove(oldPath)`, `os.Remove(tmpPath)`, `os.Rename(exePath, oldPath)`, `os.Rename(tmpPath, exePath)`, `os.Rename(oldPath, exePath)`},
	"updates.go:cleanupBackup":     {`os.Remove(exePath + ".old")`},
}

// Match direct calls on server and client instances as well as package functions.
// Get is also used for request headers and EXIF metadata.
var allowedCalls = map[string][]string{
	"main.go:run":              {`srv.Serve(listener)`},
	"main.go:resume":           {`client.Get(url + "/instance/" + challenge)`},
	"updates.go:fetchRelease":  {`client.Do(req)`},
	"updates.go:downloadAsset": {`client.Do(req)`, `client.Do(req2)`, `res.Header.Get("Location")`},
	"main.go:api":              {`r.Header.Get("Origin")`, `r.Header.Get("X-Booth")`},
	"main.go:handler":          {`r.Header.Get("Sec-Fetch-Site")`},
	"catalog.go:metadata":      {`x.Get(exif.Orientation)`},
}

func rendered(n ast.Node) string {
	var buf bytes.Buffer
	if err := format.Node(&buf, token.NewFileSet(), n); err != nil {
		panic(err)
	}
	return buf.String()
}

func goBoundaries(name string, src []byte) []string {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, src, 0)
	if err != nil {
		return []string{err.Error()}
	}
	var issues []string
	report := func(n ast.Node, tip string) {
		issues = append(issues, fmt.Sprintf("%s: %s", fset.Position(n.Pos()), tip))
	}
	packages := map[string]string{}
	for _, imp := range f.Imports {
		path, _ := strconv.Unquote(imp.Path.Value)
		alias := filepath.Base(path)
		if imp.Name != nil {
			alias = imp.Name.Name
		}
		packages[alias] = path
		if alias == "." {
			report(imp, "请使用具名导入以检查边界")
		}
		switch {
		case path == "net/http" && (name == "main.go" || name == "images.go" || name == "updates.go"):
		case path == "net/url" && name == "updates.go":
		case path == "net" && name == "main.go":
		case path == "net" || strings.HasPrefix(path, "net/"):
			report(imp, "新增网络依赖，请复用 main.go 的回环服务或 updates.go 的版本检查")
		}
	}
	for _, decl := range f.Decls {
		scope := name + ":"
		if fn, ok := decl.(*ast.FuncDecl); ok {
			scope += fn.Name.Name
		}
		calls := map[ast.Expr]*ast.CallExpr{}
		ast.Inspect(decl, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.BasicLit:
				if x.Kind != token.STRING {
					break
				}
				literal, _ := strconv.Unquote(x.Value)
				if strings.Contains(literal, "://") && !(name == "main.go" && literal == "http://") &&
					!(name == "updates.go" && (literal == "https://api.github.com/repos/polaris-cloud/booth-select/releases/latest" || literal == "https://api.github.com/repos/polaris-cloud/booth-select/releases/assets/")) {
					report(x, "外部地址只允许 updates.go 中的固定 GitHub 正式发布接口")
				}
			case *ast.ValueSpec:
				for _, id := range x.Names {
					if id.Name == "releaseAPI" && rendered(x) != `releaseAPI = "https://api.github.com/repos/polaris-cloud/booth-select/releases/latest"` {
						report(x, "请保留固定发布接口")
					}
					if id.Name == "releaseAssetPrefix" && rendered(x) != `releaseAssetPrefix = "https://api.github.com/repos/polaris-cloud/booth-select/releases/assets/"` {
						report(x, "请保留固定发布资产前缀")
					}
					if name == "main.go" && id.Name == "host" {
						report(x, "请在 run 内从回环地址构造 host")
					}
				}
			case *ast.AssignStmt:
				if scope == "main.go:run" {
					for _, lhs := range x.Lhs {
						if rendered(lhs) == "host" && rendered(x) != `host := fmt.Sprintf("127.0.0.1:%d", *port)` {
							report(x, "请将 host 限制到 127.0.0.1")
						}
					}
				}
			case *ast.CallExpr:
				calls[x.Fun] = x
			case *ast.Ident:
				if x.Name != "writeJSON" && x.Name != "publish" {
					break
				}
				if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name == x {
					break
				}
				if call := calls[x]; call == nil || !slices.Contains(mutations[scope], rendered(call)) {
					report(x, "writeJSON 仅限进度和配置，publish 仅限核验后的交付目录")
				}
			case *ast.SelectorExpr:
				call := calls[x]
				method := x.Sel.Name
				switch method {
				case "ListenAndServe", "ListenAndServeTLS", "Serve", "ServeTLS", "Get", "Head", "Post", "PostForm", "Do", "RoundTrip", "Dial", "DialContext":
					if call == nil || !slices.Contains(allowedCalls[scope], rendered(call)) {
						report(x, "请复用回环监听或可选更新，禁止额外请求和监听")
					}
				case "MoveFile", "MoveFileEx", "RenamexNp", "Renameat2", "Remove", "RemoveAll", "Rename", "WriteFile", "OpenFile", "Create", "CreateTemp", "Mkdir", "MkdirAll", "MkdirTemp", "Truncate", "Symlink", "Link", "Chmod", "Chown", "Chtimes", "WriteAt", "Write", "WriteString":
					if call == nil || !slices.Contains(mutations[scope], rendered(call)) {
						report(x, "活动目录只读，请将写入限定到本机状态、缩略图缓存或交付暂存目录")
					}
				}
				id, ok := x.X.(*ast.Ident)
				if !ok {
					break
				}
				switch packages[id.Name] {
				case "net":
					if scope != "main.go:run" || call == nil || rendered(call) != `net.Listen("tcp4", host)` {
						report(x, "只能从 main.go:run 监听本机回环地址")
					}
				case "net/http":
					switch method {
					case "NewRequestWithContext":
						okFetch := scope == "updates.go:fetchRelease" && call != nil && rendered(call) == `http.NewRequestWithContext(ctx, http.MethodGet, releaseAPI, nil)`
						okAsset := scope == "updates.go:downloadAsset" && call != nil && (rendered(call) == `http.NewRequestWithContext(ctx, http.MethodGet, assetURL, nil)` || rendered(call) == `http.NewRequestWithContext(ctx, http.MethodGet, loc, nil)`)
						if !okFetch && !okAsset {
							report(x, "请仅以 GET 查询固定 releaseAPI 或已核验的发布资产地址，不发送本机数据")
						}
					case "Client":
						if scope != "main.go:resume" && scope != "updates.go:fetchRelease" && scope != "updates.go:downloadAsset" {
							report(x, "HTTP 客户端仅限本机恢复和可选更新")
						}
					case "DefaultTransport":
						if scope != "updates.go:updateStatus" && scope != "updates.go:installUpdate" {
							report(x, "仅在更新检查和安装中使用传输层")
						}
					case "NewRequest", "DefaultClient", "Transport":
						report(x, "请复用回环监听或可选更新，禁止额外请求和监听")
					}
				}
			}
			return true
		})
	}
	return issues
}

var external = regexp.MustCompile("(?i)([a-z][a-z0-9+.-]*:|[\x60\"'(=]\\s*)//")

func webBoundaries(name string, src []byte) []string {
	var issues []string
	for i, line := range strings.Split(string(src), "\n") {
		if name == "web/settings.js" && strings.TrimSpace(line) == `link.href = "https://github.com/polaris-cloud/booth-select/releases";` {
			continue
		}
		line = strings.ReplaceAll(line, `xmlns="http://www.w3.org/2000/svg"`, "")
		if name == "web/app.js" && strings.TrimSpace(line) == `const ns = "http://www.w3.org/2000/svg";` {
			continue
		}
		if external.MatchString(line) {
			issues = append(issues, fmt.Sprintf("%s:%d: 请将网页资源嵌入 web/，只请求同源服务", name, i+1))
		}
	}
	return issues
}

func TestArchitecture(t *testing.T) {
	must(t, filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path == "checks" || path == "dist" || path != "." && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		name := filepath.ToSlash(path)
		var check func(string, []byte) []string
		switch {
		case strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go"):
			check = goBoundaries
		case strings.HasPrefix(name, "web/"):
			check = webBoundaries
		default:
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, issue := range check(name, src) {
			t.Error(issue)
		}
		return nil
	}))
}

func TestArchitectureExamples(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		allow      bool
	}{
		{"extra.go", `import files "os"; func read(){ files.Open(path) }`, true},
		{"extra.go", `import files "os"; func del(){ files.Remove(path) }`, false},
		{"catalog.go", "func scan(){ source.OpenFile(path, flags, perm) }", false},
		{"images.go", `import "os"; func image(){os.Remove(p.Path)}`, false},
		{"extra.go", "func bad(){writeJSON(source, data)}", false},
		{"extra.go", "func move(){publish(source,target)}", false},
		{"extra.go", "var move=publish", false},
		{"extra.go", "func move(){windows.MoveFile(from,to)}", false},
		{"main.go", `func run(){ host:=":8080" }`, false},
		{"main.go", `import "net"; func run(){ net.Listen("tcp4",":80") }`, false},
		{"extra.go", `import h "net/http"; var get=h.Get`, false},
		{"main.go", `import "net/http"; func other(){srv:=http.Server{Addr:":8080"};srv.ListenAndServe()}`, false},
		{"main.go", `func resume(){client.Get(other)}`, false},
		{"updates.go", `func checkRelease(){client.Do(other)}`, false},
		{"updates.go", `import "net/http"; func checkRelease(){http.NewRequestWithContext(ctx,http.MethodGet,other,nil)}`, false},
		{"web/other.css", "div{background:url(//example.invalid/img)}", false},
		{"web/other.js", "fetch('https://example.invalid')", false},
		{"web/other.js", "fetch('/api/save')", true},
	} {
		var issues []string
		if strings.HasPrefix(tc.name, "web/") {
			issues = webBoundaries(tc.name, []byte(tc.body))
		} else {
			issues = goBoundaries(tc.name, []byte("package main\n"+tc.body))
		}
		if (len(issues) == 0) != tc.allow || len(issues) > 0 && !strings.Contains(issues[0], tc.name+":") {
			t.Errorf("%s %s: %v", tc.name, tc.body, issues)
		}
	}
}
