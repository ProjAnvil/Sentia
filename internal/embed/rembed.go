package embed

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/rostamlabs/rembed"
)

// RembedEmbedder runs a local neural embedding model in-process via rembed
// (pure Go, no cgo; weights are downloaded from the Hugging Face Hub on first
// load and cached). Experimental backend for the vector index — the local hash
// embedder stays the zero-dependency default (D6).
type RembedEmbedder struct {
	model *rembed.Embedder
	// prefix is the e5-family instruction prefix. The store.Embedder contract
	// embeds queries and documents through the same method, so the symmetric
	// "query: " on both sides is used (valid per e5 usage notes).
	prefix string
}

// NewRembed loads a model by Hugging Face id, local repo dir, or converted dir.
func NewRembed(ref string, opts ...rembed.Option) (*RembedEmbedder, error) {
	m, err := rembed.Load(ref, opts...)
	if err != nil {
		return nil, err
	}
	return &RembedEmbedder{model: m, prefix: "query: "}, nil
}

func (e *RembedEmbedder) Dim() int { return e.model.Dim() }

// ---------------------------------------------------------------------------
// DownloadToCache: progress-reporting weights pre-download (D9)
// ---------------------------------------------------------------------------

// Implementation-choice record (D9 brief): rembed v0.3.1
// (v0.3.1-0.20260826212454-19d673b357bd, pinned in go.mod) exposes NO progress
// option — Option only covers quantization/dim/workers/disk-weights — and its
// hub package (internal/hub) cannot be imported from here. So the download is
// our own: DownloadToCache pre-fetches the model's files into rembed's cache
// layout (<cache>/<org--name>/<file>, file-existence skip), after which
// rembed.Load finds everything present and does zero network IO of its own.
// What is pre-fetched: config.json (to gate unsupported architectures before
// any large transfer) and the weights (model.safetensors, or the shard index
// plus every shard it names). The remaining KB-scale tokenizer/pooling files
// are left to Load's own Ensure — they carry no progress value. The cache
// layout, integrity headers (X-Linked-Etag/X-Linked-Size on the redirect hop),
// temp-file naming (.rembed-dl-*, so rembed's sweepStaleTemps reclaims our
// orphans too) and the model-type allowlist mirror internal/hub/hub.go; the
// duplication is deliberate and must be re-audited when the pinned rembed
// version moves.

// hubModelIDRe mirrors rembed's internal hub id shape (org/name).
var hubModelIDRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*/[A-Za-z0-9._-]+$`)

// hubSupportedModelTypes mirrors rembed's internal hub architecture allowlist
// (which in turn mirrors internal/model's): DownloadToCache refuses an
// unsupported model_type after fetching only config.json, before any large
// transfer.
var hubSupportedModelTypes = map[string]bool{
	"bert": true, "distilbert": true, "modernbert": true, "qwen3": true,
	"gemma3_text": true, "gemma3": true, "nomic_bert": true, "roberta": true,
	"xlm-roberta": true, "mpnet": true,
}

// errHubNotFound marks a per-file 404 so the weights fetch can fall back from
// model.safetensors to the shard-index set (hub.fetch precedent).
var errHubNotFound = errors.New("")

// DownloadToCache pre-downloads ref's model files into rembed's cache
// directory (skipping files already cached) so a later NewRembed(ref) loads
// without network IO. progress, when non-nil, receives the cumulative
// downloaded byte count and the total expected bytes (0 = unknown — an
// indeterminate progress UI keys off the zero total). A ref that resolves to
// a local directory needs no download and returns nil immediately; the small
// metadata files (tokenizer, pooling, modules.json) are deliberately left to
// rembed.Load's own fetch (KB-scale, no progress value). Completed shards of
// a sharded model stay cached on a mid-set failure — the retry resumes from
// them instead of restarting the multi-GB download.
func DownloadToCache(ref string, progress func(bytes, total int64)) error {
	name := strings.TrimPrefix(ref, "hf:")
	forceHub := strings.HasPrefix(ref, "hf:")
	if !forceHub {
		if fi, statErr := os.Stat(name); statErr == nil {
			if fi.IsDir() {
				return nil // local ref: Load reads it from disk, nothing to pre-download
			}
		} else if !os.IsNotExist(statErr) {
			return fmt.Errorf("rembed: %q: %w", ref, statErr)
		}
	}
	if !hubModelIDRe.MatchString(name) || strings.Contains(name, "..") {
		return fmt.Errorf("rembed: %q is neither a model directory nor a Hugging Face model id (org/name)", ref)
	}
	if !forceHub {
		// Mirror rembed's local-path heuristic: an org/name whose parent
		// segment IS a local directory must fail as a missing local path, not
		// silently turn into network egress.
		if parent := filepath.Dir(name); parent != "." {
			if pfi, err := os.Stat(parent); err == nil && pfi.IsDir() {
				return fmt.Errorf("rembed: model directory %q does not exist (its parent does — assuming a local path; use %q to load from the Hugging Face Hub)", name, "hf:"+name)
			}
		}
	}
	cache, err := rembedCacheDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(cache, strings.ReplaceAll(name, "/", "--"))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// config.json first and alone: its model_type decides whether the weights
	// transfer may start at all (hub.Ensure ordering).
	if _, err := fetchHubFile(name, "config.json", dir, nil, nil); err != nil {
		return err
	}
	var cfg struct {
		ModelType string `json:"model_type"`
	}
	raw, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if err == nil {
		err = json.Unmarshal(raw, &cfg)
	}
	if err != nil {
		return fmt.Errorf("rembed: %s: config.json: %w", name, err)
	}
	if !hubSupportedModelTypes[cfg.ModelType] {
		return fmt.Errorf("rembed: %s: model_type %q is not supported", name, cfg.ModelType)
	}
	// Cumulative progress across the weights file(s). A file already in the
	// cache counts as fully transferred (bytes += total += size), so a
	// re-triggered download of a cached model reports 100% instead of an
	// indeterminate 0/0.
	var bytes, total int64
	totalKnown := true
	report := func() {
		if progress == nil {
			return
		}
		t := int64(0)
		if totalKnown {
			t = total
		}
		progress(bytes, t)
	}
	fetchWeightsFile := func(file string) error {
		if sz := hubCachedSize(dir, file); sz > 0 {
			bytes += sz
			total += sz
			report()
			return nil
		}
		_, err := fetchHubFile(name, file, dir,
			func(size int64) {
				if size > 0 {
					total += size
				} else {
					totalKnown = false
				}
				report()
			},
			func(n int64) {
				bytes += n
				report()
			})
		return err
	}
	// A single model.safetensors is the common case; a 404 falls back to the
	// shard index plus every shard it names (hub.fetchWeights precedent).
	err = fetchWeightsFile("model.safetensors")
	if err == nil {
		report()
		return nil
	} else if !errors.Is(err, errHubNotFound) {
		return err
	}
	if _, err := fetchHubFile(name, "model.safetensors.index.json", dir, nil, nil); err != nil {
		return fmt.Errorf("rembed: %s has neither model.safetensors nor a shard index: %w", name, err)
	}
	raw, err = os.ReadFile(filepath.Join(dir, "model.safetensors.index.json"))
	if err != nil {
		return err
	}
	var idx struct {
		WeightMap map[string]string `json:"weight_map"`
	}
	if err := json.Unmarshal(raw, &idx); err != nil {
		return fmt.Errorf("rembed: %s: bad shard index: %w", name, err)
	}
	seen := make(map[string]struct{})
	shards := make([]string, 0, len(idx.WeightMap))
	for _, f := range idx.WeightMap {
		// The index is downloaded and untrusted: a shard name is joined into a
		// filesystem path, so reject anything that is not a plain filename.
		if !validHubShardName(f) {
			return fmt.Errorf("rembed: %s: unsafe shard name %q in index", name, f)
		}
		if _, ok := seen[f]; ok {
			continue
		}
		seen[f] = struct{}{}
		shards = append(shards, f)
	}
	sort.Strings(shards)
	for _, shard := range shards {
		if err := fetchWeightsFile(shard); err != nil {
			return err
		}
	}
	report()
	return nil
}

// hubCachedSize returns the byte size of an already-cached repo file, 0 when
// the file is not cached yet (DownloadToCache's cached-file fast path).
func hubCachedSize(dir, name string) int64 {
	if fi, err := os.Stat(filepath.Join(dir, filepath.FromSlash(name))); err == nil && fi.Mode().IsRegular() {
		return fi.Size()
	}
	return 0
}

// validHubShardName accepts plain filenames only (safetensors.ValidShardName
// mirror): no separators, no parent traversal, non-empty.
func validHubShardName(name string) bool {
	return name != "" && !strings.ContainsAny(name, `/\`) && !strings.Contains(name, "..")
}

// CacheDir resolves the shared rembed model cache: $REMBED_CACHE, else the
// user cache dir + /rembed. Hosts opening a kbcli engine pass this root so
// engine downloads and Sentia's own embedder load see the same files.
func CacheDir() (string, error) {
	if env := os.Getenv("REMBED_CACHE"); env != "" {
		return env, nil
	}
	base, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("rembed: no cache dir (set REMBED_CACHE): %w", err)
	}
	return filepath.Join(base, "rembed"), nil
}

// rembedCacheDir keeps the local name used by the download path.
func rembedCacheDir() (string, error) { return CacheDir() }

// fetchHubFile downloads one file into dir unless it is already cached
// (returning the cached size), atomically (tmp + rename under rembed's
// .rembed-dl-* prefix), verifying the transfer before the rename: the
// X-Linked-Size/X-Linked-Etag integrity headers appear on the redirect hop
// and are captured in CheckRedirect (hub.fetch precedent), so a proxy error
// page or truncated body can never poison the cache. onStart, when non-nil,
// receives the expected size once the response headers are in (0 = unknown);
// onDelta receives streaming byte deltas.
func fetchHubFile(modelID, name, dir string, onStart func(int64), onDelta func(int64)) (int64, error) {
	dst := filepath.Join(dir, filepath.FromSlash(name))
	if fi, err := os.Stat(dst); err == nil {
		return fi.Size(), nil
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return 0, err
	}
	var wantSHA string
	var wantSize int64 = -1
	client := &http.Client{
		Timeout: 15 * time.Minute,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if r := via[len(via)-1].Response; r != nil {
				if etag := strings.Trim(r.Header.Get("X-Linked-Etag"), `W/"`); len(etag) == 64 {
					wantSHA = etag
				}
				if v := r.Header.Get("X-Linked-Size"); v != "" {
					_, _ = fmt.Sscan(v, &wantSize)
				}
			}
			return nil
		},
	}
	url := fmt.Sprintf("https://huggingface.co/%s/resolve/main/%s", modelID, name)
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", "rembed/0.3")
	if tok := hubToken(); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("rembed: fetching %s/%s: %w", modelID, name, err)
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return 0, fmt.Errorf("rembed: %s has no %s%w", modelID, name, errHubNotFound)
	case http.StatusUnauthorized, http.StatusForbidden:
		hint := "no HF_TOKEN is set"
		if hubToken() != "" {
			hint = "an HF token is set but may be invalid or lack access"
		}
		return 0, fmt.Errorf("rembed: %s: HTTP %s — the repo does not exist, is gated, or is private (%s)", modelID, resp.Status, hint)
	default:
		return 0, fmt.Errorf("rembed: fetching %s/%s: HTTP %s", modelID, name, resp.Status)
	}
	if onStart != nil {
		size := wantSize
		if size <= 0 {
			size = resp.ContentLength
		}
		onStart(size)
	}
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".rembed-dl-*")
	if err != nil {
		return 0, err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	hasher := sha256.New()
	var delta countingWriter
	delta.onDelta = onDelta
	_, cerr := io.Copy(io.MultiWriter(tmp, hasher, &delta), resp.Body)
	n := delta.n
	if cerr == nil {
		cerr = tmp.Close()
	} else {
		_ = tmp.Close()
	}
	if cerr != nil {
		return 0, fmt.Errorf("rembed: downloading %s/%s: %w", modelID, name, cerr)
	}
	if wantSize > 0 && n != wantSize {
		return 0, fmt.Errorf("rembed: %s/%s truncated: %d of %d bytes", modelID, name, n, wantSize)
	}
	if resp.ContentLength > 0 && n != resp.ContentLength {
		return 0, fmt.Errorf("rembed: %s/%s truncated: %d of %d bytes", modelID, name, n, resp.ContentLength)
	}
	if wantSHA != "" {
		if got := hex.EncodeToString(hasher.Sum(nil)); got != wantSHA {
			return 0, fmt.Errorf("rembed: %s/%s content hash mismatch — corrupt transfer or interfering proxy", modelID, name)
		}
	}
	if err := os.Rename(tmp.Name(), dst); err != nil {
		return 0, err
	}
	return n, nil
}

// countingWriter forwards written byte counts to onDelta (streaming progress).
type countingWriter struct {
	n       int64
	onDelta func(int64)
}

func (w *countingWriter) Write(p []byte) (int, error) {
	w.n += int64(len(p))
	if w.onDelta != nil {
		w.onDelta(int64(len(p)))
	}
	return len(p), nil
}

// hubToken resolves a Hugging Face access token for gated/private repos,
// mirroring rembed's hub.hfToken: $HF_TOKEN / $HUGGING_FACE_HUB_TOKEN first,
// then the token file the hf/huggingface-cli login writes. "" = anonymous.
func hubToken() string {
	for _, env := range []string{"HF_TOKEN", "HUGGING_FACE_HUB_TOKEN"} {
		if v := strings.TrimSpace(os.Getenv(env)); v != "" {
			return v
		}
	}
	var paths []string
	if home := os.Getenv("HF_HOME"); home != "" {
		paths = append(paths, filepath.Join(home, "token"))
	}
	if home, err := os.UserHomeDir(); err == nil {
		paths = append(paths, filepath.Join(home, ".cache", "huggingface", "token"))
	}
	for _, p := range paths {
		if b, err := os.ReadFile(p); err == nil {
			if v := strings.TrimSpace(string(b)); v != "" {
				return v
			}
		}
	}
	return ""
}

// Version identifies the embedding generation this embedder writes:
// "rembed:" + model ref (the ref as loaded; rembed normalizes away an
// "hf:" prefix). Phase-2 re-embed compares it against the EmbedderVer stamped
// on KnowledgeRecord rows to decide which vectors are stale.
func (e *RembedEmbedder) Version() string { return "rembed:" + e.model.Model() }

// Embed encodes text into a fixed-length vector.
func (e *RembedEmbedder) Embed(text string) ([]float32, error) {
	vecs, err := e.model.Embed(context.Background(), []string{e.prefix + text})
	if err != nil {
		return nil, err
	}
	if len(vecs) != 1 {
		return nil, fmt.Errorf("rembed: expected 1 vector, got %d", len(vecs))
	}
	return vecs[0], nil
}

func (e *RembedEmbedder) Close() error { return e.model.Close() }
