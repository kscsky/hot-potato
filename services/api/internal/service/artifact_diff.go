package service

import (
	"context"
	"io"
	"regexp"
	"strconv"
	"strings"

	"hotpotato/api/internal/apperr"
)

const (
	maxDiffLines    = 2000
	maxDiffReadSize = 8 << 20
)

var hunkHeaderPattern = regexp.MustCompile(`^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@`)

type DiffLine struct {
	Kind    string
	Text    string
	OldLine *int
	NewLine *int
}

type ArtifactDiff struct {
	ArtifactID string
	Truncated  bool
	Lines      []DiffLine
}

// ReadDiff renders a stored unified diff as line records without exposing the
// storage key or host paths. Only diff artifacts are accepted.
func (a *Artifacts) ReadDiff(
	ctx context.Context, workspaceID, artifactID string,
) (ArtifactDiff, error) {
	artifact, reader, err := a.OpenArtifact(ctx, workspaceID, artifactID)
	if err != nil {
		return ArtifactDiff{}, err
	}
	defer reader.Close()
	if artifact.Kind != "diff" {
		return ArtifactDiff{}, apperr.BadRequest(
			"artifact_not_diff", "只有 diff 产物可以按行查看。",
		)
	}
	data, err := io.ReadAll(io.LimitReader(reader, maxDiffReadSize+1))
	if err != nil {
		return ArtifactDiff{}, apperr.Internal()
	}
	truncated := len(data) > maxDiffReadSize
	if truncated {
		data = data[:maxDiffReadSize]
	}
	lines, lineTruncated := parseUnifiedDiff(string(data), maxDiffLines)
	return ArtifactDiff{
		ArtifactID: artifact.ID,
		Truncated:  truncated || lineTruncated,
		Lines:      lines,
	}, nil
}

func parseUnifiedDiff(text string, limit int) ([]DiffLine, bool) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	rawLines := strings.Split(text, "\n")
	if len(rawLines) > 0 && rawLines[len(rawLines)-1] == "" {
		rawLines = rawLines[:len(rawLines)-1]
	}
	lines := make([]DiffLine, 0, min(len(rawLines), limit))
	truncated := false
	oldLine, newLine := 0, 0
	inHunk := false
	for _, raw := range rawLines {
		if len(lines) >= limit {
			truncated = true
			break
		}
		if strings.HasPrefix(raw, "@@") {
			match := hunkHeaderPattern.FindStringSubmatch(raw)
			if match == nil {
				inHunk = false
				lines = append(lines, DiffLine{Kind: "meta", Text: raw})
				continue
			}
			oldStart, _ := strconv.Atoi(match[1])
			newStart, _ := strconv.Atoi(match[2])
			oldLine = oldStart
			newLine = newStart
			inHunk = true
			lines = append(lines, DiffLine{Kind: "hunk", Text: raw})
			continue
		}
		switch {
		case strings.HasPrefix(raw, "diff "),
			strings.HasPrefix(raw, "index "),
			strings.HasPrefix(raw, "new file mode "),
			strings.HasPrefix(raw, "deleted file mode "),
			strings.HasPrefix(raw, "similarity index "),
			strings.HasPrefix(raw, "rename from "),
			strings.HasPrefix(raw, "rename to "):
			inHunk = false
			lines = append(lines, DiffLine{Kind: "meta", Text: raw})
		case inHunk && strings.HasPrefix(raw, "+"):
			value := newLine
			lines = append(lines, DiffLine{
				Kind: "add", Text: raw[1:], NewLine: &value,
			})
			newLine++
		case inHunk && strings.HasPrefix(raw, "-"):
			value := oldLine
			lines = append(lines, DiffLine{
				Kind: "del", Text: raw[1:], OldLine: &value,
			})
			oldLine++
		case !inHunk:
			lines = append(lines, DiffLine{Kind: "meta", Text: raw})
		case strings.HasPrefix(raw, " "):
			oldValue, newValue := oldLine, newLine
			lines = append(lines, DiffLine{
				Kind: "context", Text: raw[1:], OldLine: &oldValue, NewLine: &newValue,
			})
			oldLine++
			newLine++
		default:
			lines = append(lines, DiffLine{Kind: "meta", Text: raw})
		}
	}
	return lines, truncated
}
