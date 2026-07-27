package gitlabx

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"unicode/utf8"

	gitlab "gitlab.com/gitlab-org/api/client-go"
)

// ArtifactEntry describes one file inside a job's artifact archive.
type ArtifactEntry struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

func (s *Service) ListJobArtifacts(ctx context.Context, project string, jobID int, maxArchiveBytes int64) ([]ArtifactEntry, bool, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, false, err
	}
	reader, _, err := s.client.Jobs.GetJobArtifacts(pid, int64(jobID), gitlab.WithContext(ctx))
	if err != nil {
		return nil, false, mapError(err)
	}
	limited := io.LimitReader(reader, maxArchiveBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, false, err
	}
	truncated := int64(len(data)) > maxArchiveBytes
	if truncated {
		data = data[:maxArchiveBytes]
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		// Archive too large to index within the cap.
		return nil, true, nil
	}
	entries := make([]ArtifactEntry, 0, len(zr.File))
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		entries = append(entries, ArtifactEntry{Path: f.Name, Size: int64(f.UncompressedSize64)})
	}
	return entries, truncated, nil
}

func (s *Service) GetArtifactFile(ctx context.Context, project string, jobID int, artifactPath string, maxBytes int64) (*FileContent, error) {
	pid, err := s.resolve(project)
	if err != nil {
		return nil, err
	}
	reader, _, err := s.client.Jobs.DownloadSingleArtifactsFile(pid, int64(jobID), artifactPath, gitlab.WithContext(ctx))
	if err != nil {
		return nil, mapError(err)
	}
	data, err := io.ReadAll(io.LimitReader(reader, maxBytes+1))
	if err != nil {
		return nil, err
	}
	out := &FileContent{Path: artifactPath, Size: len(data)}
	if int64(len(data)) > maxBytes {
		data = data[:maxBytes]
		out.Truncated = true
	}
	if utf8.Valid(data) {
		out.Encoding = "text"
		out.Content = string(data)
	} else {
		out.Encoding = "base64"
		out.Content = base64.StdEncoding.EncodeToString(data)
	}
	return out, nil
}
