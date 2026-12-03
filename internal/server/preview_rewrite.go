package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

const (
	previewMaxBasePathBytes = 256
	previewMaxRewriteBytes  = 8 << 20 // 8 MiB cap so large binaries/media stream unmodified
)

// normalizePreviewBasePath validates an optional tunnel path prefix (such as "/p35047").
// Empty or "/" returns "" so dedicated-origin and LAN previews run with zero rewriting.
func normalizePreviewBasePath(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" || s == "/" {
		return "", nil
	}
	if len(s) > previewMaxBasePathBytes {
		return "", errors.New("preview base_path is too long")
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c <= 0x20 || c == 0x7f || c == '\\' || c == '?' || c == '#' || c == '\'' || c == '"' || c == '<' || c == '>' {
			return "", errors.New("invalid preview base_path")
		}
	}
	if !strings.HasPrefix(s, "/") || strings.HasPrefix(s, "//") {
		return "", errors.New("preview base_path must start with a single /")
	}
	s = strings.TrimRight(s, "/")
	if s == "" {
		return "", nil
	}
	if strings.Contains(s, "//") {
		return "", errors.New("invalid preview base_path")
	}
	lower := strings.ToLower(s)
	if strings.Contains(lower, "%2f") || strings.Contains(lower, "%5c") || strings.Contains(lower, "%00") {
		return "", errors.New("invalid preview base_path")
	}
	for _, seg := range strings.Split(s[1:], "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", errors.New("invalid preview base_path segment")
		}
	}
	return s, nil
}

func previewCookiePath(basePath string) string {
	if basePath == "" {
		return "/"
	}
	return basePath
}

func prefixRelativePath(path, basePath string) string {
	if basePath == "" || !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") {
		return path
	}
	if path == basePath ||
		strings.HasPrefix(path, basePath+"/") ||
		strings.HasPrefix(path, basePath+"?") ||
		strings.HasPrefix(path, basePath+"#") {
		return path
	}
	return basePath + path
}

func stripBasePathFromHeaderURL(h http.Header, headerName, basePath string) {
	if basePath == "" {
		return
	}
	val := h.Get(headerName)
	if val == "" {
		return
	}
	u, err := url.Parse(val)
	if err != nil {
		return
	}
	if u.Path == basePath {
		u.Path = "/"
		u.RawPath = ""
		h.Set(headerName, u.String())
		return
	}
	if strings.HasPrefix(u.Path, basePath+"/") {
		u.Path = strings.TrimPrefix(u.Path, basePath)
		if u.RawPath != "" && strings.HasPrefix(u.RawPath, basePath+"/") {
			u.RawPath = strings.TrimPrefix(u.RawPath, basePath)
		} else {
			u.RawPath = ""
		}
		h.Set(headerName, u.String())
	}
}

func prefixRelativeLocation(h http.Header, basePath string) {
	if basePath == "" {
		return
	}
	loc := h.Get("Location")
	if loc == "" {
		return
	}
	if strings.HasPrefix(loc, "/") && !strings.HasPrefix(loc, "//") {
		h.Set("Location", prefixRelativePath(loc, basePath))
	}
}

var (
	reHTMLAttrURL  = regexp.MustCompile(`(?i)(\b(?:href|src|action|poster|data)\s*=\s*)(["'])(/[^"'<>]*)(["'])`)
	reHTMLSrcset   = regexp.MustCompile(`(?i)(\bsrcset\s*=\s*)(["'])([^"']*)(["'])`)
	reHTMLStyleTag = regexp.MustCompile(`(?is)(<style\b[^>]*>)(.*?)(</style>)`)
	reHTMLHeadOpen = regexp.MustCompile(`(?i)<head\b[^>]*>`)
	reCSSURLQuoted = regexp.MustCompile(`(?i)(url\(\s*)(["'])(/[^"']+)(["'])(\s*\))`)
	reCSSURLBare   = regexp.MustCompile(`(?i)(url\(\s*)(/[^)\s"']+)(\s*\))`)
	reCSSImport    = regexp.MustCompile(`(?i)(@import\s+)(["'])(/[^"']+)(["'])`)
	reJSFromImport = regexp.MustCompile(`(\b(?:from|import)\s*)(["'])(/[^"'\r\n]+)(["'])`)
	reJSDynImport  = regexp.MustCompile(`(\bimport\s*\(\s*)(["'])(/[^"'\r\n]+)(["'])(\s*\))`)
)

func rewritePreviewResponse(resp *http.Response, basePath string, targetPort int) error {
	if basePath == "" || resp == nil || resp.Body == nil {
		return nil
	}
	if resp.Header.Get("Content-Encoding") != "" {
		return nil
	}
	mediaType, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil {
		return nil
	}
	kind := previewRewriteKind(mediaType)
	if kind == "" {
		return nil
	}
	if resp.ContentLength > previewMaxRewriteBytes {
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, previewMaxRewriteBytes+1))
	if err != nil {
		return err
	}
	if len(raw) > previewMaxRewriteBytes {
		resp.Body = struct {
			io.Reader
			io.Closer
		}{
			Reader: io.MultiReader(bytes.NewReader(raw), resp.Body),
			Closer: resp.Body,
		}
		return nil
	}
	_ = resp.Body.Close()

	var rewritten []byte
	switch kind {
	case "html":
		rewritten = rewritePreviewHTML(raw, basePath, targetPort)
	case "css":
		rewritten = rewritePreviewCSS(raw, basePath)
	case "js":
		rewritten = rewritePreviewJS(raw, basePath)
	default:
		rewritten = raw
	}
	resp.Body = io.NopCloser(bytes.NewReader(rewritten))
	resp.ContentLength = int64(len(rewritten))
	resp.Header.Set("Content-Length", strconv.Itoa(len(rewritten)))
	resp.Header.Del("ETag")
	return nil
}

func previewRewriteKind(mediaType string) string {
	switch strings.ToLower(mediaType) {
	case "text/html", "application/xhtml+xml":
		return "html"
	case "text/css":
		return "css"
	case "text/javascript", "application/javascript", "application/x-javascript", "application/ecmascript", "text/ecmascript":
		return "js"
	default:
		return ""
	}
}

func rewritePreviewHTML(raw []byte, basePath string, targetPort int) []byte {
	s := string(raw)
	s = reHTMLStyleTag.ReplaceAllStringFunc(s, func(block string) string {
		m := reHTMLStyleTag.FindStringSubmatch(block)
		if len(m) != 4 {
			return block
		}
		return m[1] + string(rewritePreviewCSS([]byte(m[2]), basePath)) + m[3]
	})
	s = reHTMLAttrURL.ReplaceAllStringFunc(s, func(match string) string {
		m := reHTMLAttrURL.FindStringSubmatch(match)
		if len(m) != 5 {
			return match
		}
		return m[1] + m[2] + prefixRelativePath(m[3], basePath) + m[4]
	})
	s = reHTMLSrcset.ReplaceAllStringFunc(s, func(match string) string {
		m := reHTMLSrcset.FindStringSubmatch(match)
		if len(m) != 5 {
			return match
		}
		parts := strings.Split(m[3], ",")
		for i, part := range parts {
			trimmed := strings.TrimSpace(part)
			if !strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "//") {
				continue
			}
			lead := part[:len(part)-len(strings.TrimLeft(part, " \t\r\n"))]
			fields := strings.Fields(trimmed)
			if len(fields) == 0 {
				continue
			}
			rest := strings.TrimPrefix(trimmed, fields[0])
			parts[i] = lead + prefixRelativePath(fields[0], basePath) + rest
		}
		return m[1] + m[2] + strings.Join(parts, ",") + m[4]
	})
	shim := previewRuntimeShim(basePath, targetPort)
	if loc := reHTMLHeadOpen.FindStringIndex(s); loc != nil {
		s = s[:loc[1]] + shim + s[loc[1]:]
	} else {
		s = shim + s
	}
	return []byte(s)
}

func rewritePreviewCSS(raw []byte, basePath string) []byte {
	s := string(raw)
	s = reCSSURLQuoted.ReplaceAllStringFunc(s, func(match string) string {
		m := reCSSURLQuoted.FindStringSubmatch(match)
		if len(m) != 6 {
			return match
		}
		return m[1] + m[2] + prefixRelativePath(m[3], basePath) + m[4] + m[5]
	})
	s = reCSSURLBare.ReplaceAllStringFunc(s, func(match string) string {
		m := reCSSURLBare.FindStringSubmatch(match)
		if len(m) != 4 {
			return match
		}
		return m[1] + prefixRelativePath(m[2], basePath) + m[3]
	})
	s = reCSSImport.ReplaceAllStringFunc(s, func(match string) string {
		m := reCSSImport.FindStringSubmatch(match)
		if len(m) != 5 {
			return match
		}
		return m[1] + m[2] + prefixRelativePath(m[3], basePath) + m[4]
	})
	return []byte(s)
}

func rewritePreviewJS(raw []byte, basePath string) []byte {
	s := string(raw)
	s = reJSFromImport.ReplaceAllStringFunc(s, func(match string) string {
		m := reJSFromImport.FindStringSubmatch(match)
		if len(m) != 5 {
			return match
		}
		return m[1] + m[2] + prefixRelativePath(m[3], basePath) + m[4]
	})
	s = reJSDynImport.ReplaceAllStringFunc(s, func(match string) string {
		m := reJSDynImport.FindStringSubmatch(match)
		if len(m) != 6 {
			return match
		}
		return m[1] + m[2] + prefixRelativePath(m[3], basePath) + m[4] + m[5]
	})
	return []byte(s)
}

func previewRuntimeShim(basePath string, targetPort int) string {
	bpJSON, _ := json.Marshal(basePath)
	return fmt.Sprintf(
		`<script data-gtmux-preview-shim>(function(){var B=%s,PT=%d;if(!B||window.__gtmuxPreviewShim)return;window.__gtmuxPreviewShim=1;`+
			`function pfx(p){if(!p||p[0]!=="/"||p.slice(0,2)==="//")return p;if(p===B||p.indexOf(B+"/")===0||p.indexOf(B+"?")===0||p.indexOf(B+"#")===0)return p;return B+p;}`+
			`function rw(u,ws){if(typeof u!=="string"){if(u&&typeof u.href==="string")u=u.href;else return u;}if(!u)return u;if(u[0]==="/"&&u[1]!=="/")return pfx(u);`+
			`if(/^(https?|wss?):\/\//i.test(u)){try{var x=new URL(u,location.href),lh=(x.hostname==="127.0.0.1"||x.hostname==="localhost"||x.hostname==="[::1]"||x.hostname==="::1")&&String(x.port)===String(PT);`+
			`if(lh){var pr=ws?(location.protocol==="https:"?"wss:":"ws:"):location.protocol;return pr+"//"+location.host+pfx(x.pathname)+x.search+x.hash;}`+
			`var so=ws?(x.host===location.host&&(x.protocol==="ws:"||x.protocol==="wss:")):(x.origin===location.origin);`+
			`if(so)return x.protocol+"//"+x.host+pfx(x.pathname)+x.search+x.hash;}catch(e){}}return u;}`+
			`if(window.fetch){var _f=window.fetch;window.fetch=function(i,o){if(typeof i==="string"||(typeof URL!=="undefined"&&i instanceof URL))i=rw(i,false);return _f.call(this,i,o);};}`+
			`if(window.XMLHttpRequest){var _o=XMLHttpRequest.prototype.open;XMLHttpRequest.prototype.open=function(m,u){arguments[1]=rw(u,false);return _o.apply(this,arguments);};}`+
			`if(window.WebSocket){var _W=window.WebSocket;window.WebSocket=function(u,p){var nu=rw(u,true);return arguments.length>1?new _W(nu,p):new _W(nu);};window.WebSocket.prototype=_W.prototype;window.WebSocket.CONNECTING=_W.CONNECTING;window.WebSocket.OPEN=_W.OPEN;window.WebSocket.CLOSING=_W.CLOSING;window.WebSocket.CLOSED=_W.CLOSED;}`+
			`if(window.history){["pushState","replaceState"].forEach(function(k){var fn=history[k];if(fn)history[k]=function(s,t,u){if(u!==undefined&&u!==null)arguments[2]=rw(String(u),false);return fn.apply(this,arguments);};});}`+
			`if(window.Element&&Element.prototype.setAttribute){var _sa=Element.prototype.setAttribute;Element.prototype.setAttribute=function(n,v){if(typeof n==="string"&&typeof v==="string"&&/^(href|src|action|poster)$/i.test(n)&&v[0]==="/"&&v[1]!=="/")v=pfx(v);return _sa.call(this,n,v);};}`+
			`})();</script>`,
		string(bpJSON),
		targetPort,
	)
}
