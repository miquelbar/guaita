package server

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"guaita/herdr"
)

const maxProjectFile = 64 << 20

var documentTypes = map[string]string{
	".pdf": "application/pdf", ".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg",
	".webp": "image/webp", ".gif": "image/gif", ".zip": "application/zip",
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	".pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
	".doc":  "application/msword", ".xls": "application/vnd.ms-excel", ".ppt": "application/vnd.ms-powerpoint",
}

type projectFile struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	Size     int64  `json:"size"`
	relative string
	info     os.FileInfo
	root     string
}

// Match whole Markdown links, inline code and standalone paths. Keep the original
// token as the lookup key so the UI never constructs a file URL from a path.
var fileToken = regexp.MustCompile(`!?\[[^\]\n]*\]\(([^\n]*?)\)(?:$|[\s|.,;!*])|\x60([^\x60\n]+)\x60|(?:^|[\s|])([^\s|<>\x60\[\]()]*\.[a-zA-Z0-9]+[.,;!]*)`)

func projectPath(dir, raw string) string {
	raw = strings.TrimSuffix(strings.TrimPrefix(raw, "<"), ">")
	if strings.HasPrefix(raw, "file:///") {
		raw = strings.TrimPrefix(raw, "file://")
	}
	path, err := url.PathUnescape(raw)
	if err != nil || len(path) > 4096 || strings.ContainsAny(path, ":\\?#") || strings.Contains(path, "//") || strings.IndexFunc(path, unicode.IsControl) >= 0 {
		return ""
	}
	if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		path = home + path[1:]
	}
	path = strings.TrimPrefix(path, "./")
	if filepath.IsAbs(path) {
		if !strings.HasPrefix(path, dir+string(filepath.Separator)) {
			return ""
		}
		path = path[len(dir)+1:]
	}
	if !filepath.IsLocal(path) || filepath.Clean(path) != path || documentTypes[strings.ToLower(filepath.Ext(path))] == "" {
		return ""
	}
	parts := strings.Split(filepath.ToSlash(path), "/")
	if len(parts) > 32 {
		return ""
	}
	for _, part := range parts {
		if strings.HasPrefix(part, ".") {
			return ""
		}
	}
	return path
}

func regularProjectFile(root *os.Root, path string) os.FileInfo {
	for parent := filepath.Dir(path); parent != "."; parent = filepath.Dir(parent) {
		info, err := root.Lstat(parent)
		if err != nil || !info.IsDir() {
			return nil
		}
	}
	info, err := root.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > maxProjectFile {
		return nil
	}
	return info
}

func projectFiles(dir string, activity *herdr.ActivitySnapshot) map[string]projectFile {
	if activity == nil || activity.Recovered || activity.Messages == nil || activity.Session == "" || !filepath.IsAbs(dir) {
		return nil
	}
	dir = filepath.Clean(dir)
	canonical, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil
	}
	home, _ := os.UserHomeDir()
	if canonical == home || canonical == filepath.Dir(canonical) || strings.HasPrefix(home, canonical+string(filepath.Separator)) {
		return nil
	}
	root, err := os.OpenRoot(canonical)
	if err != nil {
		return nil
	}
	defer root.Close()
	files := make(map[string]projectFile)
	messages := *activity.Messages
	remaining := 128
	for i := len(messages) - 1; i >= 0; i-- {
		msg := messages[i]
		if msg.Role != "agent" || !strings.Contains(msg.Text, ".") {
			continue
		}
		for _, match := range fileToken.FindAllStringSubmatch(msg.Text, -1) {
			raw := match[1] + match[2] + strings.TrimRight(match[3], ".,;!")
			if raw == "" || len(raw) > 4096 {
				continue
			}
			if _, ok := files[raw]; ok {
				continue
			}
			path := projectPath(dir, raw)
			if path == "" {
				continue
			}
			if remaining == 0 {
				return files
			}
			remaining--
			info := regularProjectFile(root, path)
			if info == nil {
				continue
			}
			key := fmt.Sprintf("%s\x00%s\x00%s\x00%d\x00%d", activity.Session, canonical, path, info.Size(), info.ModTime().UnixNano())
			files[raw] = projectFile{
				ID:   fmt.Sprintf("%x", sha256.Sum256([]byte(key))),
				Name: info.Name(), Type: documentTypes[strings.ToLower(filepath.Ext(path))], Size: info.Size(),
				relative: path, info: info, root: canonical,
			}
			if len(files) >= 32 {
				return files
			}
		}
	}
	return files
}

func (s *Server) handleProjectFile(w http.ResponseWriter, r *http.Request) {
	if !s.checkRemoteAuth(w, r) {
		return
	}
	if !s.isSameOriginRequest(r) {
		http.Error(w, "Forbidden", 403)
		return
	}
	// Revalidate the selected conversation for each transfer, including range requests.
	status, _, preferred, err := s.pollPane(s.preferredPane(r))
	if err != nil || status.NativeSession.Value == "" || preferred != "" && status.PaneID != preferred {
		http.NotFound(w, r)
		return
	}
	activity, _ := s.activitySnapshot(status, herdr.ReadConversationCapture)
	for _, ref := range projectFiles(status.WorkingDir, activity) {
		if ref.ID != r.PathValue("id") {
			continue
		}
		root, err := os.OpenRoot(ref.root)
		if err != nil {
			break
		}
		defer root.Close()
		expected := regularProjectFile(root, ref.relative)
		if expected == nil || !os.SameFile(ref.info, expected) {
			break
		}
		file, err := root.Open(ref.relative)
		if err != nil {
			break
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil || !os.SameFile(info, expected) || info.Size() != ref.Size || !info.ModTime().Equal(ref.info.ModTime()) {
			break
		}
		var header [512]byte
		n, _ := file.ReadAt(header[:], 0)
		preview := ref.Type == "application/pdf" || strings.HasPrefix(ref.Type, "image/")
		detected := http.DetectContentType(header[:n])
		if preview && detected != ref.Type {
			break
		}
		if !preview && !validDownload(ref.Name, header[:n]) {
			break
		}
		disposition := "attachment"
		if preview && !r.URL.Query().Has("download") {
			disposition = "inline"
		}
		w.Header().Set("Content-Type", ref.Type)
		w.Header().Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": ref.Name}))
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		http.ServeContent(w, r, ref.Name, info.ModTime(), io.NewSectionReader(file, 0, ref.Size))
		return
	}
	http.NotFound(w, r)
}

// Validate the container signature before offering a binary download.
func validDownload(name string, header []byte) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".zip", ".docx", ".pptx", ".xlsx":
		return bytes.HasPrefix(header, []byte("PK\x03\x04")) || bytes.HasPrefix(header, []byte("PK\x05\x06"))
	case ".doc", ".ppt", ".xls":
		return bytes.HasPrefix(header, []byte("\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1"))
	}
	return false
}
