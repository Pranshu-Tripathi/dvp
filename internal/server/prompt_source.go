package server

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"

	"dv/internal/store"
)

var githubRepoName = regexp.MustCompile(`^[a-zA-Z0-9-]+/[a-zA-Z0-9_.-]+$`)
var commitID = regexp.MustCompile(`^[0-9a-f]{40}$`)

func cleanPromptSource(source store.PromptSource) (store.PromptSource, error) {
	source.Repo = strings.TrimSuffix(strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(source.Repo), "https://github.com/"), "/"), ".git")
	source.Ref = strings.TrimSpace(source.Ref)
	source.Folder = strings.Trim(strings.TrimSpace(source.Folder), "/")
	if !githubRepoName.MatchString(source.Repo) || strings.HasSuffix(source.Repo, "/.") || strings.HasSuffix(source.Repo, "/..") {
		return source, errors.New("enter a GitHub repository as owner/repository or its HTTPS URL")
	}
	if source.Folder != "" && (!fs.ValidPath(source.Folder) || source.Folder == "." || strings.Contains(source.Folder, "\\")) {
		return source, errors.New("enter a folder path relative to the source repository")
	}
	return source, nil
}

func promptGroup(path string) string {
	switch path {
	case "system.md", "scope.md", "plan.md", "plan-review.md", "build.md", "review.md":
		return "prompts"
	}
	if strings.HasPrefix(path, "skills/") {
		return "skills"
	}
	return ""
}

const archiveLimit = 128 << 20
const libraryLimit = 64 << 20

func limitedRead(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err == nil && int64(len(data)) > limit {
		err = errors.New("the prompt source exceeds the download size limit")
	}
	return data, err
}

func githubPromptData(ctx context.Context, token, path, accept string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/repos/"+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		// A redirect URL for a private archive can contain a temporary credential.
		return nil, errors.New("could not reach GitHub to fetch the prompt source")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("GitHub returned %s. Check the repository, ref, and read access", resp.Status)
	}
	return limitedRead(resp.Body, limit)
}

func fetchPromptFiles(ctx context.Context, source store.PromptSource) (string, map[string]store.PromptFile, error) {
	token := os.Getenv("GITHUB_PAT")
	if token == "" {
		if out, err := exec.CommandContext(ctx, "gh", "auth", "token", "--hostname", "github.com").Output(); err == nil {
			token = strings.TrimSpace(string(out))
		}
	}
	ref := source.Ref
	if ref == "" {
		ref = "HEAD"
	}
	data, err := githubPromptData(ctx, token, source.Repo+"/commits/"+url.PathEscape(ref), "application/vnd.github.sha", 128)
	if err != nil {
		return "", nil, err
	}
	sha := strings.TrimSpace(string(data))
	if !commitID.MatchString(sha) {
		return "", nil, errors.New("GitHub returned an invalid commit")
	}
	archive, err := githubPromptData(ctx, token, source.Repo+"/zipball/"+sha, "application/vnd.github+json", archiveLimit)
	if err != nil {
		return "", nil, err
	}
	files, err := promptArchive(archive, source.Folder)
	return sha, files, err
}

// Read only regular files in the selected folder. Archive entries never become local paths.
func promptArchive(data []byte, folder string) (map[string]store.PromptFile, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	files := map[string]store.PromptFile{}
	remaining := int64(libraryLimit)
	for _, f := range z.File {
		_, name, ok := strings.Cut(f.Name, "/")
		if !ok || f.FileInfo().IsDir() {
			continue
		}
		if folder != "" {
			name, ok = strings.CutPrefix(name, folder+"/")
			if !ok {
				continue
			}
		}
		if promptGroup(name) == "" {
			continue
		}
		if !fs.ValidPath(name) || strings.Contains(name, "\\") || !f.Mode().IsRegular() {
			return nil, fmt.Errorf("unsupported file in the source: %s", name)
		}
		if _, found := files[name]; found {
			return nil, fmt.Errorf("duplicate file: %s", name)
		}
		if f.UncompressedSize64 > uint64(remaining) {
			return nil, errors.New("selected prompts and skills exceed 64 MiB")
		}
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		content, err := limitedRead(r, remaining)
		r.Close()
		if err != nil {
			return nil, err
		}
		remaining -= int64(len(content))
		files[name] = store.PromptFile{Data: content, Executable: f.Mode().Perm()&0111 != 0}
	}
	if len(files) == 0 {
		return nil, errors.New("no prompts or skills found in this folder. Choose a folder containing system.md, stage prompts, or skills/")
	}
	return files, nil
}
