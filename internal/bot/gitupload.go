package bot

// Owner-only GitHub uploader (port of the Python repo_upload plugin).
//
//	/gitconfig username email token
//	/gitupload repo_name private/public branch_name   (reply to a .zip)   alias: /gt
//
// It talks to the GitHub Git Data API directly, so the `git` program is NOT
// needed on the server.

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"path"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"istkharmusic/internal/config"
	"istkharmusic/internal/utils"

	td "github.com/AshokShau/gotdbot"
)

const (
	githubAPI     = "https://api.github.com"
	gitConfigTTL  = 5 * time.Minute
	gitChunkFiles = 80
	gitChunkBytes = 2 * 1024 * 1024
	gitMaxFile    = 50 << 20
)

var (
	gitSkipDirs   = map[string]bool{".git": true, "__MACOSX": true}
	gitSkipFiles  = map[string]bool{".DS_Store": true}
	gitExecutable = map[string]bool{"start": true, "setup": true}
	gitRepoNameRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)

	gitCfgMu sync.Mutex
	gitCfg   gitConfigData
)

type gitConfigData struct {
	name, email, token string
	at                 time.Time
}

func setGitConfig(name, email, token string) {
	gitCfgMu.Lock()
	defer gitCfgMu.Unlock()
	gitCfg = gitConfigData{name: name, email: email, token: token, at: time.Now()}
}

func getGitConfig() (gitConfigData, bool) {
	gitCfgMu.Lock()
	defer gitCfgMu.Unlock()
	if gitCfg.token == "" || time.Since(gitCfg.at) > gitConfigTTL {
		gitCfg = gitConfigData{}
		return gitConfigData{}, false
	}
	return gitCfg, true
}

// ---------------------------------------------------------------- GitHub API

type ghError struct {
	Status  int
	Message string
}

func (e *ghError) Error() string { return fmt.Sprintf("%d %s", e.Status, e.Message) }

type ghClient struct {
	token string
	http  *http.Client
}

func (g *ghClient) do(method, p string, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, githubAPI+p, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+g.token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "NotyKavya-bot")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := g.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)

	if resp.StatusCode >= 300 {
		var e struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(data, &e)
		if e.Message == "" {
			e.Message = strings.TrimSpace(string(data))
		}
		return &ghError{Status: resp.StatusCode, Message: e.Message}
	}
	if out != nil && len(data) > 0 {
		return json.Unmarshal(data, out)
	}
	return nil
}

// headSHA returns the commit sha at the tip of a branch, or "" if it does not exist.
func (g *ghClient) headSHA(owner, repo, branch string, retries int) (string, error) {
	for attempt := 0; attempt < retries; attempt++ {
		var out struct {
			Commit struct {
				SHA string `json:"sha"`
			} `json:"commit"`
		}
		err := g.do("GET", fmt.Sprintf("/repos/%s/%s/branches/%s", owner, repo, branch), nil, &out)
		if err == nil {
			return out.Commit.SHA, nil
		}
		var ge *ghError
		if !errors.As(err, &ge) || (ge.Status != 404 && ge.Status != 409) {
			return "", err
		}
		if attempt < retries-1 {
			time.Sleep(1500 * time.Millisecond)
		}
	}
	return "", nil
}

func (g *ghClient) blob(owner, repo string, data []byte) (string, error) {
	var out struct {
		SHA string `json:"sha"`
	}
	err := g.do("POST", fmt.Sprintf("/repos/%s/%s/git/blobs", owner, repo), map[string]string{
		"content":  base64.StdEncoding.EncodeToString(data),
		"encoding": "base64",
	}, &out)
	return out.SHA, err
}

// ---------------------------------------------------------------- zip handling

type gitFile struct {
	rel string
	zf  *zip.File
}

func collectZipFiles(files []*zip.File) []gitFile {
	var out []gitFile
	for _, f := range files {
		if f.FileInfo().IsDir() || !f.Mode().IsRegular() {
			continue
		}
		name := strings.ReplaceAll(f.Name, "\\", "/")
		name = strings.TrimPrefix(name, "./")
		if name == "" || strings.HasPrefix(name, "/") {
			continue
		}
		parts := strings.Split(name, "/")
		skip := false
		for i, part := range parts {
			if part == "" || part == ".." || part == "." {
				skip = true
				break
			}
			if i < len(parts)-1 && gitSkipDirs[part] {
				skip = true
				break
			}
		}
		if skip || gitSkipFiles[parts[len(parts)-1]] {
			continue
		}
		out = append(out, gitFile{rel: name, zf: f})
	}

	// a zip that holds a single top folder (GitHub style) is uploaded without that folder
	tops := map[string]bool{}
	allNested := true
	for _, f := range out {
		i := strings.Index(f.rel, "/")
		if i < 0 {
			allNested = false
			break
		}
		tops[f.rel[:i]] = true
	}
	if allNested && len(tops) == 1 {
		for i := range out {
			out[i].rel = out[i].rel[strings.Index(out[i].rel, "/")+1:]
		}
	}
	return out
}

type treeEntry struct {
	Path    string  `json:"path"`
	Mode    string  `json:"mode"`
	Type    string  `json:"type"`
	SHA     string  `json:"sha,omitempty"`
	Content *string `json:"content,omitempty"`
}

func (g *ghClient) treeEntryFor(owner, repo string, f gitFile) (treeEntry, int, error) {
	rc, err := f.zf.Open()
	if err != nil {
		return treeEntry{}, 0, err
	}
	data, err := io.ReadAll(io.LimitReader(rc, gitMaxFile))
	_ = rc.Close()
	if err != nil {
		return treeEntry{}, 0, err
	}

	mode := "100644"
	if strings.HasSuffix(f.rel, ".sh") || gitExecutable[path.Base(f.rel)] {
		mode = "100755"
	}
	entry := treeEntry{Path: f.rel, Mode: mode, Type: "blob"}

	if len(data) > 0 && utf8.Valid(data) && !bytes.Contains(data, []byte{0}) {
		text := string(data)
		entry.Content = &text
		return entry, len(data), nil
	}

	sha, err := g.blob(owner, repo, data) // empty or binary file
	if err != nil {
		return treeEntry{}, 0, err
	}
	entry.SHA = sha
	return entry, 0, nil
}

// ---------------------------------------------------------------- upload

type gitRepoInfo struct {
	DefaultBranch string `json:"default_branch"`
	Private       bool   `json:"private"`
	HTMLURL       string `json:"html_url"`
}

func githubUpload(cfg gitConfigData, repoName string, private bool, branch string, files []gitFile) (*gitRepoInfo, error) {
	g := &ghClient{token: cfg.token, http: &http.Client{Timeout: 90 * time.Second}}

	var user struct {
		Login string `json:"login"`
	}
	if err := g.do("GET", "/user", nil, &user); err != nil {
		return nil, err
	}
	owner := user.Login

	created := false
	var repo gitRepoInfo
	err := g.do("GET", fmt.Sprintf("/repos/%s/%s", owner, repoName), nil, &repo)
	if err != nil {
		var ge *ghError
		if !errors.As(err, &ge) || ge.Status != 404 {
			return nil, err
		}
		err = g.do("POST", "/user/repos", map[string]any{
			"name":        repoName,
			"description": "Source code uploaded by bot",
			"private":     private,
			"auto_init":   true, // first commit, so the Git Data API works
		}, &repo)
		if err != nil {
			return nil, err
		}
		created = true
	}

	retries := 1
	if created {
		retries = 6
	}
	defaultBranch := repo.DefaultBranch
	branchHead, err := g.headSHA(owner, repoName, branch, retries)
	if err != nil {
		return nil, err
	}
	baseSHA := branchHead
	if baseSHA == "" {
		baseSHA, err = g.headSHA(owner, repoName, defaultBranch, retries)
		if err != nil {
			return nil, err
		}
	}
	if baseSHA == "" { // existing empty repo: make a first commit
		err = g.do("PUT", fmt.Sprintf("/repos/%s/%s/contents/README.md", owner, repoName), map[string]any{
			"message": "init",
			"content": base64.StdEncoding.EncodeToString([]byte("# init")),
			"branch":  defaultBranch,
		}, nil)
		if err != nil {
			return nil, err
		}
		baseSHA, err = g.headSHA(owner, repoName, defaultBranch, 6)
		if err != nil {
			return nil, err
		}
		if branch == defaultBranch {
			branchHead = baseSHA
		}
	}

	// build the tree in chunks
	treeSHA := ""
	var chunk []treeEntry
	chunkBytes := 0
	flush := func() error {
		if len(chunk) == 0 {
			return nil
		}
		body := map[string]any{"tree": chunk}
		if treeSHA != "" {
			body["base_tree"] = treeSHA
		}
		var out struct {
			SHA string `json:"sha"`
		}
		if err := g.do("POST", fmt.Sprintf("/repos/%s/%s/git/trees", owner, repoName), body, &out); err != nil {
			return err
		}
		treeSHA = out.SHA
		chunk = nil
		chunkBytes = 0
		return nil
	}
	for _, f := range files {
		entry, size, err := g.treeEntryFor(owner, repoName, f)
		if err != nil {
			return nil, err
		}
		chunk = append(chunk, entry)
		chunkBytes += size
		if len(chunk) >= gitChunkFiles || chunkBytes >= gitChunkBytes {
			if err := flush(); err != nil {
				return nil, err
			}
		}
	}
	if err := flush(); err != nil {
		return nil, err
	}

	// brand new repo: one clean root commit; existing repo: commit on top of the branch
	parents := []string{}
	if !created {
		parents = []string{baseSHA}
	}
	who := map[string]string{"name": cfg.name, "email": cfg.email, "date": time.Now().UTC().Format(time.RFC3339)}
	var commit struct {
		SHA string `json:"sha"`
	}
	err = g.do("POST", fmt.Sprintf("/repos/%s/%s/git/commits", owner, repoName), map[string]any{
		"message":   "Upload via bot",
		"tree":      treeSHA,
		"parents":   parents,
		"author":    who,
		"committer": who,
	}, &commit)
	if err != nil {
		return nil, err
	}

	if branchHead != "" {
		err = g.do("PATCH", fmt.Sprintf("/repos/%s/%s/git/refs/heads/%s", owner, repoName, branch),
			map[string]any{"sha": commit.SHA, "force": created}, nil)
		if err != nil {
			return nil, err
		}
	} else {
		err = g.do("POST", fmt.Sprintf("/repos/%s/%s/git/refs", owner, repoName),
			map[string]any{"ref": "refs/heads/" + branch, "sha": commit.SHA}, nil)
		if err != nil {
			return nil, err
		}
		if created {
			_ = g.do("PATCH", fmt.Sprintf("/repos/%s/%s", owner, repoName),
				map[string]any{"default_branch": branch}, nil)
			_ = g.do("DELETE", fmt.Sprintf("/repos/%s/%s/git/refs/heads/%s", owner, repoName, defaultBranch), nil, nil)
		}
	}

	return &repo, nil
}

// ---------------------------------------------------------------- handlers

func gitConfigHandler(c *td.Client, m *td.Message) error {
	if m.SenderID() != config.OwnerId {
		return td.EndGroups
	}

	f := strings.Fields(Args(m))
	if len(f) < 3 {
		_, _ = m.ReplyText(c, "<b>» "+utils.SC("usage :-")+"</b> <code>/gitconfig username email token</code>", &td.SendMessageOpts{ParseMode: "HTML"})
		return td.EndGroups
	}

	setGitConfig(f[0], f[1], f[2])
	_ = m.Delete(c, &td.DeleteMessagesOpts{Revoke: true}) // do not leave the token in the chat
	_, _ = c.SendMessage(m.ChatId,
		"✅ <b>"+utils.SC("github config set successfully!")+"</b> ("+utils.SC("valid for")+" <b>5 "+utils.SC("minutes")+"</b>)",
		&td.SendMessageOpts{ParseMode: "HTML"})
	return td.EndGroups
}

func gitUploadHandler(c *td.Client, m *td.Message) error {
	if m.SenderID() != config.OwnerId {
		return td.EndGroups
	}
	opts := &td.SendMessageOpts{ParseMode: "HTML", DisableWebPagePreview: true}

	f := strings.Fields(Args(m))
	if len(f) < 1 {
		_, _ = m.ReplyText(c, "<b>» "+utils.SC("usage :-")+"</b> <code>/gitupload repo_name private/public branch_name</code> <b>("+utils.SC("reply to a zip file")+")</b>", opts)
		return td.EndGroups
	}

	cfg, ok := getGitConfig()
	if !ok {
		_, _ = m.ReplyText(c, "<b>⚠️ "+utils.SC("config expired or not set!")+"</b>\n\n<b>» "+utils.SC("please run")+"</b> <code>/gitconfig</code> <b>"+utils.SC("first.")+"</b>", opts)
		return td.EndGroups
	}

	repoName := f[0]
	if !gitRepoNameRe.MatchString(repoName) {
		_, _ = m.ReplyText(c, "❌ "+utils.SC("invalid repo name (use letters, numbers, . _ -)"), opts)
		return td.EndGroups
	}
	private := len(f) >= 2 && strings.EqualFold(f[1], "private")
	branch := "main"
	if len(f) >= 3 {
		branch = f[2]
	}

	if m.ReplyToMessageID() == 0 {
		_, _ = m.ReplyText(c, "⚠️ "+utils.SC("please reply to a")+" <b>"+utils.SC("zip")+"</b> "+utils.SC("file!"), opts)
		return td.EndGroups
	}
	rMsg, err := getRepliedMessage(c, m)
	if err != nil {
		_, _ = m.ReplyText(c, "⚠️ "+utils.SC("please reply to a")+" <b>"+utils.SC("zip")+"</b> "+utils.SC("file!"), opts)
		return td.EndGroups
	}
	doc, isDoc := rMsg.Content.(*td.MessageDocument)
	if !isDoc || doc.Document == nil || !strings.HasSuffix(strings.ToLower(doc.Document.FileName), ".zip") {
		_, _ = m.ReplyText(c, "⚠️ "+utils.SC("please reply to a")+" <b>"+utils.SC("zip")+"</b> "+utils.SC("file!"), opts)
		return td.EndGroups
	}

	status, err := m.ReplyText(c, "<b>⏳ "+utils.SC("processing your request...")+"</b>", opts)
	if err != nil {
		return td.EndGroups
	}
	fail := func(text string) {
		_ = status.Delete(c, &td.DeleteMessagesOpts{Revoke: true})
		_, _ = m.ReplyText(c, text, opts)
	}

	file, err := rMsg.Download(c, 1, &td.DownloadFileOpts{Synchronous: true})
	if err != nil || file == nil || file.Local == nil || file.Local.Path == "" {
		fail("❌<b> " + utils.SC("error :-") + "</b> <code>zip download failed</code>")
		return td.EndGroups
	}

	zr, err := zip.OpenReader(file.Local.Path)
	if err != nil {
		fail("❌<b> " + utils.SC("error :-") + "</b> <code>" + html.EscapeString(err.Error()) + "</code>")
		return td.EndGroups
	}
	defer zr.Close()

	files := collectZipFiles(zr.File)
	if len(files) == 0 {
		fail("❌<b> " + utils.SC("error :-") + "</b> <code>Zip is empty, nothing to upload.</code>")
		return td.EndGroups
	}

	repo, err := githubUpload(cfg, repoName, private, branch, files)
	if err != nil {
		hint := ""
		var ge *ghError
		if errors.As(err, &ge) {
			switch ge.Status {
			case 401:
				hint = "\n<b>" + utils.SC("tip :-") + "</b> " + utils.SC("token wrong/expired hai, naya banao.")
			case 403:
				hint = "\n<b>" + utils.SC("tip :-") + "</b> " + utils.SC("token me repo permission do.")
			}
		}
		fail("❌<b> " + utils.SC("error :-") + "</b> <code>" + html.EscapeString(err.Error()) + "</code>" + hint)
		return td.EndGroups
	}

	visibility := "Public"
	if repo.Private {
		visibility = "Private"
	}
	_ = status.Delete(c, &td.DeleteMessagesOpts{Revoke: true})
	_, _ = m.ReplyText(c, fmt.Sprintf(
		"✅ <b>%s</b> <code>%s</code> <b>%s</b>\n\n🔒 <b>%s</b> <code>%s</code>\n🌿 <b>%s</b> <code>%s</code>\n📁 <b>%s</b> <code>%d</code>\n\n🔗 <b>%s</b> %s",
		utils.SC("repo"), html.EscapeString(repoName), utils.SC("uploaded successfully!"),
		utils.SC("visibility :-"), visibility,
		utils.SC("branch :-"), html.EscapeString(branch),
		utils.SC("files :-"), len(files),
		utils.SC("url :-"), html.EscapeString(repo.HTMLURL),
	), opts)
	return td.EndGroups
}
