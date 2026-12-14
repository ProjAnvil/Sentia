// lang.go: the demo seed content dictionary (2026-11-19 i18n + real-employee batch).
// Every user-visible string the seeder writes lives in one of the two language
// bundles (lang_en.go default / lang_zhcn.go), selected by the demo --lang flag.
// Both bundles must stay shape-identical: same row counts, same emails/repo keys,
// same structural fields — only the display strings differ. TestSeedEnglishWorld
// guards the parity on the counts the fixture tests pin.
package demo

import "fmt"

// Lang selects the demo seed content language (demo --lang flag).
type Lang string

const (
	LangEN   Lang = "en"   // default: all seed content in English
	LangZhCN Lang = "zhcn" // all seed content in Simplified Chinese
)

// ParseLang resolves a --lang flag value; empty means the English default.
func ParseLang(s string) (Lang, error) {
	switch s {
	case "", string(LangEN):
		return LangEN, nil
	case string(LangZhCN):
		return LangZhCN, nil
	}
	return "", fmt.Errorf("unsupported demo language %q (want en|zhcn)", s)
}

// AdminName localizes the bootstrap admin display name the demo command creates.
func AdminName(lang Lang) string {
	if lang == LangZhCN {
		return zhCN.adminName
	}
	return en.adminName
}

// Feature-key convention for volume rows that anchor to the two original
// features instead of a volFeatures entry.
const (
	featMain     = -1 // the balance-inquiry main feature
	featShowcase = -2 // the transfer-limits showcase feature
)

type userSeed struct{ Email, Name, Pass, Group string }

type serviceSeed struct{ Name, Description string }

type callSeed struct{ From, To, Kind, Note string }

type apiSeed struct {
	Repo, Name, Method, Path, Group, Doc, Req, Resp string
}

type redisSeed struct{ Repo, Pattern, TTL, Struct, Ser, Scene string }

type enumSeed struct {
	Repo, Code, Name, Desc, Values string
	Confirmed                      bool
}

type dbDesignSeed struct {
	Repo, Name, Desc, Tables string
	Confirmed                bool
}

// tableSpec is the typed shape of one table inside a DatabaseDesign TablesJSON
// (and the volume-pass MERGE extension).
type tableSpec struct {
	Columns    []string `json:"columns"`
	PrimaryKey string   `json:"primary_key,omitempty"`
	Note       string   `json:"note,omitempty"`
}

type reqSeed struct {
	Title, Desc, Ambiguity string
	Repos                  []string
}

// shardSeed is one system-requirement shard with its spec/plan dressing;
// ReqIdx anchors it to reqSeed entries of the same feature. Spec is the v1
// document; SpecV2, when set, seeds the newer reviewing draft on top.
type shardSeed struct {
	ReqIdx      int
	Repo        string
	Title, Desc string
	Spec        string
	SpecV2      string // newer reviewing draft; "" = single-version doc
	Plan        string
	Pipeline    string // "" = none; otherwise a pipeline-domain status
	PipelineErr string // Error text for failed pipelines
	Assignee    string // user email; "" = unassigned
}

type caseSeed struct {
	ReqIdx, ShardIdx                    int
	Title, Pre, Steps, Expected, Result string
}

// volFeatureSeed is one fabricated volume feature (B1..B8 shape); Month/Day
// ride the sprint narrative windows, FeatureKey-free — anchors come by index.
type volFeatureSeed struct {
	Title, PRD                       string
	Month, Day                       int
	SprintB                          bool
	EndState                         string
	RunMode                          string // "done" | "waiting" | "running" | "paused" | "rejected" | "none"
	RunNode                          string
	Reqs                             []reqSeed
	Shards                           []shardSeed
	Cases                            []caseSeed
	RelVersion, RelNote, RelRollback string
	ArchiveKnowledge                 bool
}

// volDefectSeed: FeatureKey is featMain / featShowcase / a volFeatures index.
type volDefectSeed struct {
	Title, Severity, EndStatus string
	Description, Pre, Steps    string
	Expected, Actual, Env      string
	CaseNo                     int // one-based within the feature; zero for exploratory findings
	FeatureKey                 int
	Repo, Reason               string
	Transitions                []string
	Reporter, Assignee         string // emails
	Comments                   []commentSeed
}

type commentSeed struct {
	AuthorEmail, Body string
}

// docCommentSeed is one forum-style comment on a doc detail (2026-11-20): Target anchors to
// a fixed demo entity — "feature-showcase" (the transfer-limits feature), "spec-main" (the
// balance-inquiry shard's spec), "plan-showcase0" (the payment shard's plan).
type docCommentSeed struct {
	Target, AuthorEmail, Body string
}

type volPipelineSeed struct {
	FeatureKey, ShardIdx   int
	Status, Stage, ErrText string
	ServiceFile            string
}

type chatSessionSeed struct {
	Title, Summary string
	Msgs           [][2]string // role, content
}

// seedContent carries EVERY display string the seeder writes, in one language.
// Structural values (emails, repo names, HTTP methods/paths, JSON schemas,
// statuses, severities, dates) are language-neutral and must match across
// bundles — only the prose differs.
type seedContent struct {
	adminName    string
	projectName  string
	projectDesc  string
	sprintAName  string
	sprintBName  string
	users        []userSeed
	services     []serviceSeed
	serviceCalls []callSeed
	// serviceFiles: per-service layered source stubs (cmd + internal/{domain,service})
	// so the perception four-piece carries real banking structure. Paths are
	// slash-form; contents stay compilable stubs.
	serviceFiles map[string][][2]string
	// repoStub note appended to the cmd main.go comment + the init-commit suffix.
	stubNote      string
	gitCommitNote string

	apis      []apiSeed
	redisKeys []redisSeed
	enums     []enumSeed
	dbDesigns []dbDesignSeed

	// main feature (balance inquiry) + its archive prerequisites.
	mainTitle       string
	mainPRD         string
	mainSRTitle     string
	mainSRDesc      string
	mainShardSpecV1 string // finalized baseline (archived at B4)
	mainShardSpecV2 string // newer reviewing draft
	mainRelNote     string
	mainRelRollback string

	// showcase feature (transfer limits): the fabricated full B1..B8 run.
	showcaseTitle string
	showcasePRD   string
	// showcaseReasons: B2 assignment reasons, aligned with the shard order
	// (payment, risk, customer).
	showcaseReasons     []string
	showcaseReqs        []reqSeed
	showcaseShards      []shardSeed
	showcaseCases       []caseSeed
	showcaseExploration string
	showcaseAcceptance  string
	showcaseRelNote     string
	showcaseRelRollback string

	// forum comments on doc details (2026-11-20).
	docComments []docCommentSeed

	// volume pass.
	volAPIs      []apiSeed
	volRedis     []redisSeed
	volEnums     []enumSeed
	volDBExt     map[string]map[string]tableSpec
	volFeatures  []volFeatureSeed
	volDefects   []volDefectSeed
	volPipelines []volPipelineSeed
	volChat      []chatSessionSeed

	// shared seed phrases.
	gatePassComment  string // gate approve comment
	rejectReason     string // B2 rejection for the gold auto-invest feature
	reqRepoReasonFmt string // requirement_repo reason suffix
	defectDescFmt    string // summary, observed result and environment
	exploreTitleFmt  string // exploration report heading
	exploreLineFmt   string // exploration report line
	kbSpecFinalFmt   string // knowledge title: finalized spec
	kbReleaseFmt     string // knowledge title: release package
	kbCaseSummaryFmt string // release_pkg case-execution footer
	casePass         string
	casePending      string
	acceptanceFmt    string
	testEnv          string // test-case runtime environment
	dbDescExtSuffix  string // db design description extension suffix
}

// bundleFor resolves the seed dictionary for a language (default English).
func bundleFor(lang Lang) *seedContent {
	if lang == LangZhCN {
		return zhCN
	}
	return en
}

// nameByEmail builds email → display name off the bundle roster.
func (c *seedContent) nameByEmail() map[string]string {
	out := make(map[string]string, len(c.users))
	for _, u := range c.users {
		out[u.Email] = u.Name
	}
	return out
}
