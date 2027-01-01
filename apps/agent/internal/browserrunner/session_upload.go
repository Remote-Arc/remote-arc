// Uploading files into the page, within the allowed types and sizes.

package browserrunner

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// uploadLimits lists the file types browser_runner may attach and the size
// limit for each class. Media files are passed to Chrome by path and hashed as
// a stream, so larger videos do not need to fit in memory.
const (
	maxDocumentUpload = 25 << 20
	maxAudioUpload    = 512 << 20
	maxVideoUpload    = 2 << 30
)

var uploadLimits = map[string]int64{
	".pdf": maxDocumentUpload, ".doc": maxDocumentUpload, ".docx": maxDocumentUpload, ".txt": maxDocumentUpload,
	".rtf": maxDocumentUpload, ".odt": maxDocumentUpload, ".csv": maxDocumentUpload, ".xlsx": maxDocumentUpload,
	".pptx": maxDocumentUpload, ".png": maxDocumentUpload, ".jpg": maxDocumentUpload, ".jpeg": maxDocumentUpload,
	".gif": maxDocumentUpload, ".webp": maxDocumentUpload,
	".mp3": maxAudioUpload, ".wav": maxAudioUpload, ".m4a": maxAudioUpload,
	".mp4": maxVideoUpload, ".mov": maxVideoUpload, ".m4v": maxVideoUpload, ".webm": maxVideoUpload,
}

const uploadTypesText = "documents (pdf, doc, docx, txt, rtf, odt, csv, xlsx, pptx), images (png, jpg, gif, webp), audio (mp3, wav, m4a) and video (mp4, mov, m4v, webm)"

func fileDigest(path string) (int64, string, error) {
	st, e := os.Stat(path)
	if e != nil {
		if errors.Is(e, os.ErrNotExist) {
			return 0, "", errors.New("FILE_NOT_FOUND: the upload file does not exist on this device.")
		}
		return 0, "", e
	}
	if !st.Mode().IsRegular() {
		return 0, "", errors.New("Upload path must be a regular file.")
	}
	limit, ok := uploadLimits[strings.ToLower(filepath.Ext(path))]
	if !ok {
		return 0, "", errors.New("UNSUPPORTED_UPLOAD_TYPE: browser_runner uploads " + uploadTypesText + ".")
	}
	if st.Size() == 0 || st.Size() > limit {
		return 0, "", fmt.Errorf("UPLOAD_SIZE_LIMIT: %s files must be between 1 byte and %d MB.", strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), "."), limit>>20)
	}
	f, e := os.Open(path)
	if e != nil {
		return 0, "", e
	}
	defer f.Close()
	h := sha256.New()
	if _, e := io.Copy(h, f); e != nil {
		return 0, "", e
	}
	return st.Size(), hex.EncodeToString(h.Sum(nil)), nil
}

func (s *session) upload(ctx context.Context, snapshotID, ref, path string) (map[string]any, error) {
	size, digest, e := fileDigest(path)
	if e != nil {
		return nil, e
	}
	frameID, e := s.refFrame(ref)
	if e != nil {
		return nil, e
	}
	cdpSession := s.frameSession(frameID)
	r, e := s.helperIn(ctx, frameID, "file_input", map[string]any{"snapshot_id": snapshotID, "ref": ref}, false)
	if e != nil {
		return nil, e
	}
	if r.Result.ObjectID == "" {
		return nil, errors.New("browser_runner could not resolve the file input.")
	}
	defer s.conn.FireIn(cdpSession, "Runtime.releaseObject", map[string]any{"objectId": r.Result.ObjectID})
	if e := s.conn.CallIn(ctx, cdpSession, "DOM.setFileInputFiles", map[string]any{"files": []string{path}, "objectId": r.Result.ObjectID}, nil); e != nil {
		return nil, e
	}
	r, e = s.helperIn(ctx, frameID, "file_state", map[string]any{"snapshot_id": snapshotID, "ref": ref}, true)
	if e != nil {
		return nil, e
	}
	var st struct {
		Files []struct {
			Name string `json:"name"`
			Size int64  `json:"size"`
		} `json:"files"`
		Label string `json:"label"`
	}
	_ = json.Unmarshal(r.Result.Value, &st)
	name := filepath.Base(path)
	status := "not_attached"
	for _, f := range st.Files {
		if f.Name == name && f.Size == size {
			status = "attached"
		}
	}
	up := Upload{Field: clip(st.Label, 120), File: name, Bytes: size, SHA256: digest, Status: status, At: stamp(s.m.now())}
	s.cp.Uploads = append(s.cp.Uploads, up)
	if status != "attached" {
		return nil, errors.New("UPLOAD_NOT_ATTACHED: the page did not keep the file. Take a new snapshot and check the field.")
	}
	return map[string]any{"upload": up}, nil
}

func (s *session) probeText(ctx context.Context, text string) (bool, map[string]any) {
	r, e := s.helper(ctx, "probe", map[string]any{"text": text}, true)
	if e != nil {
		return false, nil
	}
	var p map[string]any
	_ = json.Unmarshal(r.Result.Value, &p)
	found, _ := p["text_found"].(bool)
	return found, p
}
