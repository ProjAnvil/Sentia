// service.go: the concrete KB service. It is both the status/sync/rebuild
// surface the HTTP layer uses (through the attached Scheduler) and the
// KBSearcher seam the agent tools use. Every strict-search decision lives here
// so a chat turn cannot weaken the policy or reorder kbcli's evidence.
package kb

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/ProjAnvil/kbcli/engine"
	"github.com/projanvil/langchain-golang/core/language"

	"sentia/internal/agenttools"
	"sentia/internal/execgov"
	"sentia/internal/llm"
	"sentia/internal/model"
	"sentia/internal/perception"
	"sentia/internal/store"
)

// SearchEngine is the slice of kbcli the service calls. Tests substitute a
// fake; production passes the open engine.
type SearchEngine interface {
	Search(context.Context, engine.SearchRequest) (engine.SearchOutcome, error)
}

// Service implements agenttools.KBSearcher. When a Scheduler is attached it
// also implements kb.StatusService for the HTTP endpoints.
type Service struct {
	*Scheduler
	st       *store.Store
	engine   SearchEngine
	root     func(projectKey string) string
	newModel func() (language.ChatModel, error)
}

var (
	_ agenttools.KBSearcher = (*Service)(nil)
	_ StatusService         = (*Service)(nil)
)

// NewService wires the retrieval seam. newModel may be nil, in which case the
// settings-page ChatModel construction is used per call.
func NewService(st *store.Store, eng SearchEngine, root func(string) string, newModel func() (language.ChatModel, error)) *Service {
	if newModel == nil {
		newModel = func() (language.ChatModel, error) { return perception.NewChatModelForFeature(st, llm.FeatureKB) }
	}
	return &Service{st: st, engine: eng, root: root, newModel: newModel}
}

// SetScheduler attaches the status/sync/rebuild half of the service.
func (s *Service) SetScheduler(sched *Scheduler) { s.Scheduler = sched }

// Start runs the attached scheduler until ctx is done. A service with no
// scheduler is a pure search seam (tests).
func (s *Service) Start(ctx context.Context) {
	if s.Scheduler != nil {
		// The scheduler owns a blocking ticker loop; the caller (process bootstrap)
		// must return so the HTTP listener can start.
		go s.Scheduler.Start(ctx)
	}
}

// ResolverFor adapts the project-key root function to the scheduler's KBSResolver.
func ResolverFor(root func(string) string) KBSResolver {
	return func(st *store.Store, projectID int64) ([]engine.KB, error) {
		return KBsForProject(st, root, projectID)
	}
}

// Search builds one strict, fixed deep-RAG request from host state: the
// project's knowledge bases, resolved settings, host history and a masked
// ChatModel. It never sorts the outcome and never refuses a changed-material
// index — kbcli owns ranking and continued search.
func (s *Service) Search(ctx context.Context, projectID, sessionID int64, query, languageCode string) (result agenttools.KBSearchResult, retErr error) {
	// A governed kbcli.query must always carry its owning project. Opening the run
	// first with project_id=0 produced orphan rows that the overview showed as "-".
	if projectID <= 0 {
		return agenttools.KBSearchResult{}, errors.New("kbcli search requires a selected project")
	}
	gov, govCtx, err := beginExecGovRun(ctx, s.st, execgov.KindKBQuery, strconv.FormatInt(projectID, 10), projectID)
	if err != nil {
		return agenttools.KBSearchResult{}, err
	}
	reason := execgov.ReasonFailed
	defer func() { gov.finish(reason, retErr) }()
	ctx = govCtx

	kbs, err := KBsForProject(s.st, s.root, projectID)
	if err != nil {
		retErr = err
		return agenttools.KBSearchResult{}, err
	}
	searchable, statuses, notices := searchableKBs(s.st, kbs)
	if len(searchable) == 0 {
		retErr = errors.New(strings.Join(notices, "; "))
		return agenttools.KBSearchResult{Notices: notices, Statuses: statuses}, retErr
	}
	_, options, _, err := OptionsForProject(s.st, projectID)
	if err != nil {
		retErr = err
		return agenttools.KBSearchResult{}, err
	}
	history, err := HistoryForSearch(s.st, sessionID, query)
	if err != nil {
		retErr = err
		return agenttools.KBSearchResult{}, err
	}
	model, err := s.newModel()
	if err != nil {
		retErr = err
		return agenttools.KBSearchResult{}, err
	}
	options.IntentMode = engine.IntentDeepRAG
	options.Language = engineLang(languageCode)

	var stages []engine.StageReport
	outcome, err := s.engine.Search(ctx, engine.SearchRequest{
		KBs:     searchable,
		Query:   query,
		History: history,
		Model:   llm.MaskChatModel(s.st, model),
		Profile: engine.ProfileCustom,
		Options: options,
		Policy:  engine.PolicyStrict,
		OnStage: func(report engine.StageReport) {
			gov.progress(string(report.Name), "")
			stages = append(stages, report)
		},
	})
	err = gov.checkTimeout(err)
	if err != nil {
		retErr = err
		return agenttools.KBSearchResult{}, err
	}
	if len(stages) == 0 {
		stages = outcome.Stages
	}
	reason = execgov.ReasonCompleted
	return agenttools.KBSearchResult{
		Outcome: outcome, Stages: stages, Notices: notices, Statuses: statuses,
	}, nil
}

// searchableKBs applies the host's index states before a strict search. An
// empty status counts as not-built, as do needs-rebuild and failed; building,
// updating and has-updates keep searching the published version (spec §7.3).
func searchableKBs(st *store.Store, kbs []engine.KB) ([]engine.KB, map[string]string, []string) {
	rows := []model.KBIndex{}
	if err := st.DB().Find(&rows).Error; err != nil {
		return kbs, map[string]string{}, nil
	}
	byRoot := make(map[string]model.KBIndex, len(rows))
	for _, row := range rows {
		byRoot[realKBRoot(row.RootPath)] = row
	}
	out := make([]engine.KB, 0, len(kbs))
	statuses := make(map[string]string, len(kbs))
	notices := []string{}
	for _, kb := range kbs {
		row := byRoot[realKBRoot(kb.Root)]
		statuses[kb.ID] = row.Status
		switch row.Status {
		case "", StatusNotBuilt:
			// §7.3/R4: an empty status is an unbuilt index, not a usable one.
			notices = append(notices, "knowledge base index not built: "+kb.ID+"; ask the project admin to build it")
		case StatusNeedsRebuild:
			notices = append(notices, "knowledge base "+kb.ID+" needs a manual full rebuild (index-affecting settings changed); skipped in this search")
		case StatusFailed:
			notices = append(notices, "knowledge base "+kb.ID+" is unavailable after a failed index job; skipped in this search")
		default:
			out = append(out, kb)
		}
	}
	return out, statuses, notices
}

// engineLang keeps Sentia's zh-first posture for any locale the engine does not
// name explicitly; an unsupported strict value would fail the whole search.
func engineLang(locale string) engine.Lang {
	if locale == string(engine.LangEn) {
		return engine.LangEn
	}
	return engine.LangZh
}
