// open.go: the shared startup assembly (rembed spec §7.2). One place owns the
// store-open + settings-driven embedder selection + phase-2 index maintenance
// sequence so the three entry points (serve, demo, agent) cannot drift.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"sentia/internal/embed"
	"sentia/internal/logx"
	"sentia/internal/store"
)

// openStoreWithEmbedder opens the SQLite store under dataDir and runs the embedder
// boot sequence:
//
//	store.Open(local embedder)        — schema + vec0 migrations
//	wire(st)                          — the caller's SetVault -> Seed sequence, kept
//	                                    in its historical position between Open and
//	                                    the embedder steps (Seed writes rows into the
//	                                    local-v1 domain that the rebuild gate must
//	                                    see, so it runs before ReindexDomain)
//	selectEmbedder -> SetEmbedder     — settings-driven provider (llm.embed_provider /
//	                                    llm.embed_model; local is the zero-config default)
//	ReindexDomain(local-v1 -> active) — gated copy-based domain rebuild (synchronous)
//	go SweepPendingIndexRecords()     — one-shot compensation sweep (background)
//
// openStore is the store opener seam: production always uses store.Open (vec0 required —
// missing vec0 must fail startup, no silent degradation). Test binaries cannot load the
// sqlite-vec binding, so the openStoreWithEmbedder tests substitute store.OpenPlain here.
var openStore = store.Open

// wire may be nil. Errors are returned, never os.Exit'd — the caller owns the fatal
// policy and logs the (already contextualized) message.
func openStoreWithEmbedder(dataDir string, wire func(*store.Store) error) (*store.Store, error) {
	st, err := openStore(filepath.Join(dataDir, "sentia.db"), embed.NewLocal(store.EmbedDim))
	if err != nil {
		return nil, fmt.Errorf("open database failed: %w", err)
	}
	if wire != nil {
		if err := wire(st); err != nil {
			_ = st.Close()
			return nil, fmt.Errorf("store wiring failed: %w", err)
		}
	}
	emb, ver, err := selectEmbedder(st)
	if err != nil {
		_ = st.Close()
		// Fatal by the caller: a configured rembed provider must not silently degrade to local.
		return nil, err
	}
	st.SetEmbedder(emb)
	maybeRebuildDomain(st, ver)

	// Compensation sweep: knowledge records whose index write failed (indexed_at NULL)
	// are retried once at boot, with the active embedder. Fire-and-forget — single
	// pass, no ticker; per-row failures are logged inside the sweep itself.
	//
	// SENTIA_NO_BOOT_SWEEP=1 skips it for fixture instances (e2e): the demo seed plants
	// one deliberately-pending knowledge record for the pending-index badge specs
	// (knowledge-archive spec §10.3 E-series fixture), and a boot sweep would consume
	// that row before any test can observe it. The sweep itself is unit-tested at the
	// store level (G4) and its wiring here is covered in open_test.go.
	if os.Getenv("SENTIA_NO_BOOT_SWEEP") != "1" {
		go func() {
			n, err := st.SweepPendingIndexRecords()
			if err != nil {
				logx.Component(logx.ComponentCLI).Error(fmt.Sprintf("[boot] knowledge index sweep failed: %v", err))
				return
			}
			if n > 0 {
				logx.Component(logx.ComponentCLI).Info(fmt.Sprintf("[boot] knowledge index sweep: indexed %d pending archive record(s)", n))
			}
		}()
	}
	return st, nil
}

// maybeRebuildDomain is the domain rebuild gate (runs before the sweep goroutine starts:
// the sweep writes archive rows into the same target domain, and a swept row could
// otherwise make the gate see a "populated" target and skip the material migration
// permanently). Copy only when the active domain moved off local-v1, the target is still
// empty (a previous rebuild ran), and the local-v1 domain has rows to migrate.
//
// Extracted from openStoreWithEmbedder as its own function so the gate's branching is
// unit-testable without a loadable rembed model (openStoreWithEmbedder only reaches the
// gate with ver != local-v1 when rembed actually loads).
func maybeRebuildDomain(st *store.Store, ver string) {
	if ver == store.LocalEmbedderVersion {
		return
	}
	logx.Component(logx.ComponentCLI).Info(fmt.Sprintf("embedder: rembed provider active, retrieval domain %s", ver))
	const from = store.LocalEmbedderVersion
	if st.CountDomainChunks(ver) == 0 {
		if src := st.CountDomainChunks(from); src > 0 {
			started := time.Now()
			if err := st.ReindexDomain(from, ver); err != nil {
				// ReindexDomain is one transaction, so a failure leaves the target
				// domain empty again — the next restart retries cleanly. Local rows
				// stay on disk; boot continues (log-and-continue, matching the probe
				// sweep tone) with retrieval degraded in the new domain until then.
				logx.Component(logx.ComponentCLI).Error(fmt.Sprintf("[boot] domain rebuild %s -> %s failed after %s: %v (retry on next restart)",
					from, ver, time.Since(started), err))
			} else {
				logx.Component(logx.ComponentCLI).Info(fmt.Sprintf("[boot] domain rebuild %s -> %s: copied %d chunk(s) in %s",
					from, ver, src, time.Since(started)))
			}
		}
	}
}

// selectEmbedder resolves the settings-driven embedder (rembed spec §7): llm.embed_provider
// (enum local|rembed, empty = local — the zero-dependency default) and llm.embed_model (a
// free-text Hugging Face repo id, empty = embed.DefaultRembedRef). It returns the embedder
// plus the retrieval domain it writes (EmbedderVersion semantics: versioned embedders report
// their own domain, anything else falls back to store.LocalEmbedderVersion).
//
// A rembed load failure is returned as an error instead of os.Exit so the decision point
// stays unit-testable; the error carries the REMBED_CACHE location and the first-run
// download note because an offline first start is the dominant failure mode. After a
// successful construction the embedder's Dim() is validated against store.EmbedDim
// (checkEmbedderDim): llm.embed_model is free text, so a wrong-width model would
// otherwise boot cleanly and then fail every incremental index write and Search.
func selectEmbedder(st *store.Store) (store.Embedder, string, error) {
	provider := st.GetSetting("llm.embed_provider")
	if provider == "" {
		provider = embed.ProviderLocal
	}
	modelRef := st.GetSetting("llm.embed_model")
	emb, err := embed.NewForProvider(provider, modelRef)
	if err != nil {
		if provider == embed.ProviderRembed {
			ref := modelRef
			if ref == "" {
				ref = embed.DefaultRembedRef
			}
			err = fmt.Errorf("rembed embedder (model %q): %w — first run downloads the model (~470MB) from "+
				"the Hugging Face Hub into the rembed cache (REMBED_CACHE currently resolves to %q); "+
				"pre-seed the cache, check network access, or switch llm.embed_provider to %q",
				ref, err, rembedCacheDir(), embed.ProviderLocal)
		}
		return nil, "", err
	}
	if err := checkEmbedderDim(emb, modelRef); err != nil {
		return nil, "", err
	}
	ver := store.LocalEmbedderVersion
	if v, ok := emb.(store.VersionedEmbedder); ok && v.Version() != "" {
		ver = v.Version()
	}
	return emb, ver, nil
}

// checkEmbedderDim guards the vec0 dimension contract at boot. The vec_chunks virtual
// table is created with store.EmbedDim columns and a sqlite-vec virtual table's dimension
// is fixed at CREATE, so an embedder whose model emits a different width (llm.embed_model
// is free text — e.g. bge-m3 at 1024) would otherwise start cleanly and then fail every
// incremental index write and Search with a dimension mismatch, leaving the service alive
// but retrieval-broken. Failing boot with the configured ref and both dimensions is the
// loud, early, actionable alternative. The local embedder always passes
// (NewLocal(store.EmbedDim)). Extracted from selectEmbedder as a pure function so the
// mismatch arm is unit-testable without loading a real model.
func checkEmbedderDim(emb store.Embedder, modelRef string) error {
	if emb.Dim() == store.EmbedDim {
		return nil
	}
	ref := modelRef
	if ref == "" {
		ref = embed.DefaultRembedRef
	}
	return fmt.Errorf("embedder dimension mismatch: llm.embed_model %q produces %d-dim vectors, "+
		"but the vec_chunks vec0 table is fixed at %d dimensions (store.EmbedDim, set at table creation); "+
		"switch llm.embed_model to a %d-dim model (e.g. %q) or set llm.embed_provider to %q",
		ref, emb.Dim(), store.EmbedDim, store.EmbedDim, embed.DefaultRembedRef, embed.ProviderLocal)
}

// rembedCacheDir mirrors rembed's hub cache resolution ($REMBED_CACHE, else
// <user cache dir>/rembed) for the failure hint; rembed's hub package is internal
// and cannot be imported from here.
func rembedCacheDir() string {
	if v := os.Getenv("REMBED_CACHE"); v != "" {
		return v
	}
	if base, err := os.UserCacheDir(); err == nil {
		return filepath.Join(base, "rembed")
	}
	return "<user cache dir unavailable; set REMBED_CACHE>"
}
