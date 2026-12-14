// volume.go: the 2026-11-19 fixture thickening pass (spec 2026-11-19-demo-banking-fixture).
// Seeds a two-phase sprint narrative and enough rows that every sidebar page carries
// 5+ realistic items, with the three kanban boards full-column (spec §1.3/§4).
// i18n pass (2026-11-19): every display string comes from the language bundle; anchors
// between volume rows and the two original features are ID/key-based, never title-based,
// so both language worlds resolve identically.
//
// Contract guardrails baked into the shapes below (demo spec §0.3 + architect report):
//   - PM can review B1 and submit the B7 acceptance environment; DEV has no waiting gates.
//   - Five B6 shards belong to dev@jiade.demo and remain dispatchable.
//   - archived knowledge for the new done features goes through saveAndIndexKnowledge so
//     the single raw-insert pending release_pkg (v1.0.0) stays globally unique.
package demo

import (
	"encoding/json"
	"fmt"
	"time"

	"sentia/internal/knotapi"
	"sentia/internal/logx"
	"sentia/internal/model"
	"sentia/internal/store"
)

// at builds a fixture timestamp inside the demo narrative windows
// (sprint A: 2026-10-26..11-08, sprint B: 2026-11-16..11-29).
func at(month, day int) time.Time {
	return time.Date(2026, time.Month(month), day, 10, 0, 0, 0, time.UTC)
}

// seedVolume is the thickening pass entry: users, volume entities, runs, defects,
// meta-page additions and chat history (spec §2). mainFeatureID/showcaseFeatureID anchor
// the volume rows that reference the two original features (featMain/featShowcase keys).
func seedVolume(st *store.Store, projectID, sprintAID, sprintBID, mainFeatureID, showcaseFeatureID int64, repoIDs map[string]int64, dbIDs map[string]int64, b *seedContent) error {
	ids, err := volUserIDs(st)
	if err != nil {
		return err
	}
	names := b.nameByEmail()
	// featByKey: featMain / featShowcase / volFeatures index → feature row.
	featByKey := map[int]*model.Feature{}
	if f, ferr := st.GetFeature(mainFeatureID); ferr == nil {
		featByKey[featMain] = f
	}
	if f, ferr := st.GetFeature(showcaseFeatureID); ferr == nil {
		featByKey[featShowcase] = f
	}
	for i := range b.volFeatures {
		fx := &b.volFeatures[i]
		f, err := forgeFeature(st, fx, projectID, sprintAID, sprintBID, repoIDs, ids, names, b)
		if err != nil {
			return fmt.Errorf("volume feature %s: %w", fx.Title, err)
		}
		featByKey[i] = f
	}
	if err := seedVolumePipelines(st, featByKey, b); err != nil {
		return err
	}
	if err := seedVolumeDefects(st, featByKey, repoIDs, ids, names, b); err != nil {
		return err
	}
	if err := seedVolumeMeta(st, projectID, repoIDs, dbIDs, b); err != nil {
		return err
	}
	if err := seedVolumePerception(st, repoIDs); err != nil {
		return err
	}
	seedVolumeChat(st, ids, b)
	logx.Component(logx.ComponentDemo).Info(fmt.Sprintf("demo: volume pass done - features=%d defects=%d apis=+%d redis=+%d", len(b.volFeatures), len(b.volDefects), len(b.volAPIs), len(b.volRedis)))
	return nil
}

// volUserIDs resolves the demo accounts the volume rows reference (assignees, reporters).
func volUserIDs(st *store.Store) (map[string]int64, error) {
	out := map[string]int64{}
	for _, email := range []string{"pm@jiade.demo", "dev@jiade.demo", "qa@jiade.demo", "ops@jiade.demo", "arch@jiade.demo", "dev2@jiade.demo", "qa2@jiade.demo"} {
		u, err := st.GetUserByEmail(email)
		if err != nil {
			return nil, err
		}
		out[email] = u.ID
	}
	return out, nil
}

// forgeFeature lands one volFeature: BRs → shard SRs (+spec/plan) → cases → run →
// release → archive. Feature timestamps ride the narrative windows.
func forgeFeature(st *store.Store, fx *volFeatureSeed, projectID, sprintAID, sprintBID int64, repoIDs map[string]int64, ids map[string]int64, names map[string]string, b *seedContent) (*model.Feature, error) {
	sprintID := sprintAID
	if fx.SprintB {
		sprintID = sprintBID
	}
	f := &model.Feature{ProjectID: projectID, Title: fx.Title, Description: fx.PRD, IterationID: sprintID, CreatedBy: names["pm@jiade.demo"]}
	if err := st.CreateFeature(f); err != nil {
		return nil, err
	}
	ts := at(fx.Month, fx.Day)
	if err := st.DB().Model(f).Updates(map[string]any{"created_at": ts, "updated_at": ts}).Error; err != nil {
		return nil, err
	}
	st.IndexEntity(store.ChunkSource{EntityType: "feature", EntityID: f.ID, Title: "Feature: " + fx.Title, Text: fx.Title + "\n" + fx.PRD})

	// B1 entries + B2 spreads.
	reqs := make([]model.Requirement, len(fx.Reqs))
	for i, r := range fx.Reqs {
		reqs[i] = model.Requirement{FeatureID: f.ID, Title: r.Title, Description: r.Desc, Ambiguity: r.Ambiguity, CreatedAt: ts}
	}
	if len(reqs) > 0 {
		if err := st.ReplaceRequirements(f.ID, reqs); err != nil {
			return nil, err
		}
	}
	repoSet := map[int64]bool{}
	for i, r := range fx.Reqs {
		rr := []model.RequirementRepo{}
		for _, name := range r.Repos {
			rr = append(rr, model.RequirementRepo{RequirementID: reqs[i].ID, RepoID: repoIDs[name], RepoName: name, Reason: fmt.Sprintf(b.reqRepoReasonFmt, name, r.Desc)})
			repoSet[repoIDs[name]] = true
		}
		if len(rr) > 0 {
			if err := st.SetRequirementRepos(reqs[i].ID, rr); err != nil {
				return nil, err
			}
		}
	}
	if len(repoSet) > 0 {
		flat := make([]int64, 0, len(repoSet))
		for id := range repoSet {
			flat = append(flat, id)
		}
		if err := st.SetFeatureRepos(f.ID, flat); err != nil {
			return nil, err
		}
	}

	// Keep B2 assignments, B4/B5 documents and B6 cases on the same source item.
	srIDs := make([]int64, len(fx.Shards))
	for i, sh := range fx.Shards {
		sr := &model.SystemRequirement{FeatureID: f.ID, RepoID: repoIDs[sh.Repo], RequirementID: reqs[sh.ReqIdx].ID,
			Title: sh.Title, Description: sh.Desc, SortOrder: i + 1, CreatedBy: "demo"}
		if sh.Assignee != "" {
			sr.AssigneeID = ids[sh.Assignee]
		}
		if fx.EndState == "in_test" || fx.EndState == "accepted" || fx.EndState == "released" {
			sr.ManualDeliveryPipelineID = new(int64)
		}
		if err := st.CreateSystemRequirement(sr); err != nil {
			return nil, err
		}
		srIDs[i] = sr.ID
		if sh.Spec != "" {
			if _, err := st.SaveSpec(f.ID, sr.ID, sh.Spec); err != nil {
				return nil, err
			}
			if fx.RunMode == "done" || stepOf(fx.RunNode) > stepOf("B4") {
				// completed/in-flight past B4: the gate finalized v1 (FinalizeSpec is the only
				// path to final — the gate approve IS the human action in the fabricated history).
				if err := st.FinalizeSpec(f.ID, sr.ID); err != nil {
					return nil, err
				}
				if sh.SpecV2 != "" {
					// in-flight revision cycle: a newer reviewing draft v2 rides on top
					if _, err := st.SaveSpec(f.ID, sr.ID, sh.SpecV2); err != nil {
						return nil, err
					}
				}
			}
			if sh.Plan != "" {
				if _, err := st.SavePlan(f.ID, sr.ID, sh.Plan); err != nil {
					return nil, err
				}
				// Plans share the reviewing|final states (2026-11-20): finalized when the B5
				// gate has passed in the fabricated history — done runs, or runs with B5 done.
				if fx.RunMode == "done" || stepOf(fx.RunNode) > stepOf("B5") {
					if err := st.FinalizePlan(f.ID, sr.ID); err != nil {
						return nil, err
					}
				}
			}
		}
	}
	// Exploration report for anything at/past B3.
	var report string
	if fx.RunMode == "done" || stepOf(fx.RunNode) >= stepOf("B3") {
		report = fmt.Sprintf(b.exploreTitleFmt, fx.Title)
		for _, sh := range fx.Shards {
			report += fmt.Sprintf(b.exploreLineFmt, sh.Repo, sh.Title, sh.Desc)
		}
		if len(fx.Shards) == 0 {
			for _, r := range fx.Reqs {
				for _, repo := range r.Repos {
					report += fmt.Sprintf(b.exploreLineFmt, repo, r.Title, r.Desc)
				}
			}
		}
		if err := st.SaveExplorationReport(f.ID, report); err != nil {
			return nil, err
		}
	}
	acceptance := fmt.Sprintf(b.acceptanceFmt, fx.Title)
	passed := 0
	for _, c := range fx.Cases {
		tc := model.TestCase{FeatureID: f.ID, Title: c.Title, Preconditions: c.Pre,
			Steps: c.Steps, Expected: c.Expected, EnvRuntime: b.testEnv, Result: c.Result}
		if len(fx.Shards) > 0 {
			tc.SystemRequirementID = srIDs[c.ShardIdx]
			tc.RequirementID = reqs[fx.Shards[c.ShardIdx].ReqIdx].ID
		}
		if err := st.CreateTestCase(&tc); err != nil {
			return nil, err
		}
		result := b.casePending
		if c.Result == "pass" {
			result = b.casePass
			passed++
		}
		acceptance += fmt.Sprintf("- %s · %s · %s\n", fx.Shards[c.ShardIdx].Repo, c.Title, result)
	}
	if fx.RunMode == "done" || stepOf(fx.RunNode) >= stepOf("B7") {
		if err := st.SaveAcceptanceReport(f.ID, acceptance); err != nil {
			return nil, err
		}
	}

	// Release + archive (done features only archive knowledge).
	var releaseID int64
	if fx.RelVersion != "" {
		rel := &model.Release{FeatureID: f.ID, Version: fx.RelVersion, ReleaseNote: fx.RelNote,
			RollbackNote: fx.RelRollback, Status: "draft"}
		if fx.EndState == "released" {
			rel.Status = "archived"
		}
		if err := createBankRelease(st, rel, b, ts.Add(48*time.Hour)); err != nil {
			return nil, err
		}
		releaseID = rel.ID
		if fx.ArchiveKnowledge {
			finals, err := st.LatestFinalSpecShards(f.ID)
			if err != nil {
				return nil, err
			}
			for i := range finals {
				sh := finals[i]
				rec := &model.KnowledgeRecord{SourceType: "final_spec", SourceID: sh.SystemRequirementID, FeatureID: f.ID,
					Title:   fmt.Sprintf(b.kbSpecFinalFmt, fx.Title, sh.Version),
					Content: sh.Content, Checksum: contentChecksum(sh.Content), EmbedderVer: store.LocalEmbedderVersion}
				if err := saveAndIndexKnowledge(st, rec); err != nil {
					return nil, err
				}
			}
			relContent := rel.ReleaseNote + "\n\n" + rel.ChecklistMarkdown() + fmt.Sprintf(b.kbCaseSummaryFmt, passed, len(fx.Cases)-passed)
			relRec := &model.KnowledgeRecord{SourceType: "release_pkg", SourceID: rel.ID, FeatureID: f.ID,
				Title:   fmt.Sprintf(b.kbReleaseFmt, fx.Title, rel.Version),
				Content: relContent, Checksum: contentChecksum(relContent), EmbedderVer: store.LocalEmbedderVersion}
			if err := saveAndIndexKnowledge(st, relRec); err != nil {
				return nil, err
			}
		}
	}
	return f, forgeRun(st, fx, f, srIDs, repoIDs, ids, b, len(report), releaseID)
}

// forgeRun lands the workflow run in the feature's parked shape (spec §2.9).
func forgeRun(st *store.Store, fx *volFeatureSeed, f *model.Feature, srIDs []int64, repoIDs map[string]int64, ids map[string]int64, b *seedContent, reportSize int, releaseID int64) error {
	if fx.RunMode == "none" {
		return nil
	}
	run, err := st.CreateRun(f.ID, 0, "demo")
	if err != nil {
		return err
	}
	ts := at(fx.Month, fx.Day).Add(6 * time.Hour)
	defer func() {
		_ = st.DB().Model(&model.WorkflowRun{}).Where("id = ?", run.ID).
			Updates(map[string]any{"created_at": ts, "updated_at": ts}).Error
	}()

	nodeOutput := func(node string) string {
		switch node {
		case "B1", "B2":
			return fmt.Sprintf(`{"requirement_count":%d}`, len(fx.Reqs))
		case "B3":
			return fmt.Sprintf(`{"report_chars":%d}`, reportSize)
		case "B4":
			specs := ""
			for i, sid := range srIDs {
				if i > 0 {
					specs += ","
				}
				specs += fmt.Sprintf(`{"system_requirement_id":%d,"repo_id":%d,"spec_version":1}`, sid, shardRepoID(fx, i, repoIDs))
			}
			return fmt.Sprintf(`{"sharded":true,"specs":[%s],"template":"Spec Default","template_version":1}`, specs)
		case "B5":
			plans := ""
			for i, sid := range srIDs {
				if i > 0 {
					plans += ","
				}
				plans += fmt.Sprintf(`{"system_requirement_id":%d,"repo_id":%d,"plan_version":1}`, sid, shardRepoID(fx, i, repoIDs))
			}
			return fmt.Sprintf(`{"sharded":true,"plans":[%s],"template":"Plan Default","template_version":1}`, plans)
		case "B6":
			return fmt.Sprintf(`{"case_count":%d,"sharded":true,"template":"Testcase Default","template_version":1}`, len(fx.Cases))
		case "B7":
			return fmt.Sprintf(`{"uncovered":0,"system_requirement_count":%d}`, len(srIDs))
		case "B8":
			return fmt.Sprintf(`{"release_version":%q,"release_id":%d}`, fx.RelVersion, releaseID)
		}
		return "{}"
	}
	gateUser := func(node string) int64 {
		for _, s := range model.WorkflowSteps {
			if s.NodeID == node {
				switch s.GateRole {
				case "product":
					return ids["pm@jiade.demo"]
				case "development":
					return ids["dev@jiade.demo"]
				case "testing":
					return ids["qa@jiade.demo"]
				case "operations":
					return ids["ops@jiade.demo"]
				case "architect":
					return ids["arch@jiade.demo"]
				}
			}
		}
		return 0
	}
	allDone := func(last string) error {
		for _, s := range model.WorkflowSteps {
			if s.Step > stepOf(last) {
				break
			}
			if _, err := st.SetNodeStatus(run.ID, s.NodeID, "waiting_gate", "", ""); err != nil {
				return err
			}
			if s.NodeID == "B6" {
				if err := st.SetNodeAssignee(run.ID, s.NodeID, gateUser(s.NodeID)); err != nil {
					return err
				}
			}
			if err := st.DecideGate(run.ID, s.NodeID, true, b.gatePassComment, "demo", 1, ""); err != nil {
				return err
			}
			if _, err := st.SetNodeStatus(run.ID, s.NodeID, "done", nodeOutput(s.NodeID), ""); err != nil {
				return err
			}
		}
		return nil
	}

	if releaseID != 0 {
		if err := st.SetNodeInput(run.ID, "B8", nodeOutput("B8")); err != nil {
			return err
		}
	}
	switch fx.RunMode {
	case "done":
		if err := allDone("B8"); err != nil {
			return err
		}
		if err := st.SetRunStatus(run.ID, "done", ""); err != nil {
			return err
		}
		for _, to := range []string{"specified", "planned", "in_test", "accepted", "released"} {
			if err := st.AdvanceFeature(f.ID, to, "demo", 1); err != nil {
				return err
			}
		}
	case "waiting":
		if err := allDone(prevNode(fx.RunNode)); err != nil {
			return err
		}
		if _, err := st.SetNodeStatus(run.ID, fx.RunNode, "waiting_gate", nodeOutput(fx.RunNode), ""); err != nil {
			return err
		}
		if uid := gateUser(fx.RunNode); uid != 0 {
			if err := st.SetNodeAssignee(run.ID, fx.RunNode, uid); err != nil {
				return err
			}
		}
		if err := st.SetRunStatus(run.ID, "waiting_gate", fx.RunNode); err != nil {
			return err
		}
		// Feature state: the passed gates advance the state chain up to the parked stage.
		for _, to := range featureStatesUpTo(prevNode(fx.RunNode)) {
			if err := st.AdvanceFeature(f.ID, to, "demo", 1); err != nil {
				return err
			}
		}
	case "running":
		if err := allDone(prevNode(fx.RunNode)); err != nil {
			return err
		}
		if _, err := st.SetNodeStatus(run.ID, fx.RunNode, "running", "", ""); err != nil {
			return err
		}
		if err := st.SetRunStatus(run.ID, "running", fx.RunNode); err != nil {
			return err
		}
		for _, to := range featureStatesUpTo(prevNode(fx.RunNode)) {
			if err := st.AdvanceFeature(f.ID, to, "demo", 1); err != nil {
				return err
			}
		}
	case "paused":
		if err := allDone(prevNode(fx.RunNode)); err != nil {
			return err
		}
		if _, err := st.SetNodeStatus(run.ID, fx.RunNode, "running", "", ""); err != nil {
			return err
		}
		if err := st.SetRunStatus(run.ID, "paused", fx.RunNode); err != nil {
			return err
		}
	case "rejected":
		if err := allDone("B1"); err != nil {
			return err
		}
		if _, err := st.SetNodeStatus(run.ID, fx.RunNode, "waiting_gate", nodeOutput(fx.RunNode), ""); err != nil {
			return err
		}
		if err := st.DecideGate(run.ID, fx.RunNode, false, b.rejectReason, "demo", 1, "B1"); err != nil {
			return err
		}
	}
	return nil
}

// seedVolumePipelines lands the agent pipelines (+ task rows) referenced by shards.
// Shard rows resolve by (feature, sort_order = ShardIdx+1) — title-free anchors.
func seedVolumePipelines(st *store.Store, featByKey map[int]*model.Feature, b *seedContent) error {
	for _, p := range b.volPipelines {
		f := featByKey[p.FeatureKey]
		if f == nil {
			continue
		}
		var sr model.SystemRequirement
		if err := st.DB().Where("feature_id = ? AND sort_order = ?", f.ID, p.ShardIdx+1).First(&sr).Error; err != nil {
			return err
		}
		sh := b.volFeatures[p.FeatureKey].Shards[p.ShardIdx]
		now := store.Now()
		ap := &model.AgentPipeline{
			FeatureID: f.ID, RepoID: sr.RepoID, SystemRequirementID: sr.ID,
			SpecVersion: 1, SpecSnapshot: sh.Spec, PlanSnapshot: sh.Plan,
			PluginSnapshot: "[]", BaseBranch: "main",
			BranchName: fmt.Sprintf("sentia/feature-%d-demo", f.ID),
			Executor:   "claude", Status: p.Status, Stage: p.Stage, Error: p.ErrText,
			CreatedBy: "demo", HeartbeatAt: now.Add(24 * time.Hour), CreatedAt: now,
		}
		if p.Status == "success" || p.Status == "failed" {
			ap.StartedAt = now.Add(-2 * time.Hour)
			ap.FinishedAt = now.Add(-30 * time.Minute)
			ap.DiffStat = fmt.Sprintf(`[{"path":"internal/service/%[1]s.go","add":42,"del":3},{"path":"internal/service/%[1]s_test.go","add":88,"del":0}]`, p.ServiceFile)
			if p.Status == "success" {
				ap.TestReport = `{"passed":6,"failed":0,"skipped":0}`
			} else {
				ap.TestReport = `{"passed":4,"failed":2,"skipped":0}`
			}
		} else {
			ap.StartedAt = now.Add(-20 * time.Minute)
		}
		if err := st.DB().Create(ap).Error; err != nil {
			return err
		}
		task := &model.AgentPipelineTask{PipelineID: ap.ID, RepoID: sr.RepoID, SystemRequirementID: sr.ID,
			BranchName: ap.BranchName, DispatchStatus: "done"}
		if err := st.DB().Create(task).Error; err != nil {
			return err
		}
	}
	return nil
}

// seedVolumeDefects lands the QA board rows: create (open) → transitions → reason
// backfill → comments. Events+audit ride TransitionDefect (spec §3.4). Reporter/comment
// anchors are account emails resolved through the bundle roster names.
func seedVolumeDefects(st *store.Store, featByKey map[int]*model.Feature, repoIDs map[string]int64, ids map[string]int64, names map[string]string, b *seedContent) error {
	for i, d := range b.volDefects {
		f := featByKey[d.FeatureKey]
		if f == nil {
			return fmt.Errorf("defect %s: feature key %d not found", d.Title, d.FeatureKey)
		}
		row := &model.Defect{Title: d.Title, Severity: d.Severity, FeatureID: f.ID, RepoID: repoIDs[d.Repo],
			Description:   fmt.Sprintf(b.defectDescFmt, d.Description, d.Actual, d.Env),
			Preconditions: d.Pre, Steps: d.Steps, Expected: d.Expected,
			CreatedBy: names[d.Reporter]}
		if d.CaseNo > 0 {
			cases, err := st.ListTestCases(f.ID, 0)
			if err != nil {
				return err
			}
			if d.CaseNo > len(cases) {
				return fmt.Errorf("defect %s: case %d not found", d.Title, d.CaseNo)
			}
			row.TestCaseID = cases[d.CaseNo-1].ID
		}
		if d.Assignee != "" {
			row.AssigneeID = ids[d.Assignee]
		}
		if err := st.CreateDefect(row); err != nil {
			return err
		}
		ts := at(11, 17+i%3)
		for _, to := range d.Transitions {
			if err := st.TransitionDefect(row.ID, to, "demo", 1); err != nil {
				return fmt.Errorf("defect %s → %s: %w", d.Title, to, err)
			}
		}
		upd := map[string]any{"created_at": ts, "updated_at": ts}
		if d.Reason != "" {
			upd["reject_reason"] = d.Reason
		}
		if err := st.DB().Model(row).Updates(upd).Error; err != nil {
			return err
		}
		for _, cm := range d.Comments {
			if err := st.CreateDefectComment(&model.DefectComment{DefectID: row.ID, AuthorID: ids[cm.AuthorEmail],
				Author: names[cm.AuthorEmail], Body: cm.Body}); err != nil {
				return err
			}
		}
	}
	return nil
}

// seedVolumeMeta lands the API / redis / enum / db-design volume rows.
func seedVolumeMeta(st *store.Store, projectID int64, repoIDs, dbIDs map[string]int64, b *seedContent) error {
	for i, a := range b.volAPIs {
		ka, err := knotapi.ImportLegacyAPI(st.DB(), knotapi.LegacyAPIInput{
			GroupName: a.Repo, Name: a.Name, Method: a.Method, Endpoint: a.Path,
			Type: "http", GroupPath: a.Group, Doc: a.Doc,
			RequestSchema: a.Req, ResponseSchema: a.Resp, Order: 20 + i,
		})
		if err != nil {
			return err
		}
		st.IndexEntity(store.ChunkSource{EntityType: "api", EntityID: int64(ka.ID), Title: "接口 " + a.Name,
			Text: fmt.Sprintf("%s %s %s\n%s", ka.Type, ka.Method, ka.Endpoint, a.Doc)})
	}
	for _, k := range b.volRedis {
		design := &model.RedisKeyDesign{RepoID: repoIDs[k.Repo], KeyPattern: k.Pattern, TTL: k.TTL,
			ValueStruct: k.Struct, Serialization: k.Ser, Scenario: k.Scene}
		if err := st.CreateRedisKey(design); err != nil {
			return err
		}
		st.IndexEntity(store.ChunkSource{EntityType: "redis_key", EntityID: design.ID, Title: "Redis key " + k.Pattern,
			Text: fmt.Sprintf("key=%s ttl=%s value=%s 序列化=%s 场景=%s", k.Pattern, k.TTL, k.Struct, k.Ser, k.Scene)})
	}
	// Enum additions: 2 confirmed + 1 draft (loan overdue_level, M3+ outsourced-collections rule TBD).
	for _, e := range b.volEnums {
		row := &model.EnumDesign{RepoID: repoIDs[e.Repo], ProjectID: projectID, Code: e.Code,
			Name: e.Name, Description: e.Desc, ValuesJSON: e.Values, Source: "ai"}
		if e.Confirmed {
			row.Status = "confirmed"
			if err := st.CreateDesign(store.DesignKindEnum, row); err != nil {
				return err
			}
		} else if _, _, err := st.UpsertDesignDraft(store.DesignKindEnum, row); err != nil {
			return err
		}
	}
	// Database-design thickening: (repo, name) is unique, so the sprint-B volume tables
	// MERGE into the two existing rows' TablesJSON instead of landing new rows — wealth_db
	// (confirmed) gains orders/nav_history, loan_db (draft) gains the certificate/batch
	// tables. Row counts stay 5 confirmed + 2 draft (demo_fixture_test contract). The
	// merge decodes into map[string]any so unknown sibling keys (e.g. "unique") survive.
	for name, tables := range b.volDBExt {
		var row model.DatabaseDesign
		if err := st.DB().Where("name = ?", name).First(&row).Error; err != nil {
			return err
		}
		merged := map[string]any{}
		if err := json.Unmarshal([]byte(row.TablesJSON), &merged); err != nil {
			return err
		}
		for tblName, spec := range tables {
			raw, err := json.Marshal(spec)
			if err != nil {
				return err
			}
			dec := map[string]any{}
			if err := json.Unmarshal(raw, &dec); err != nil {
				return err
			}
			merged[tblName] = dec
		}
		raw, err := json.Marshal(merged)
		if err != nil {
			return err
		}
		if err := st.DB().Model(&row).Updates(map[string]any{
			"tables_json": string(raw),
			"description": row.Description + b.dbDescExtSuffix,
		}).Error; err != nil {
			return err
		}
	}
	return nil
}

// seedVolumePerception backfills one done perception task per demo repo. The seed writes
// design materials (confirmed enum/database rows) directly, bypassing the perception
// pipeline — without a task row the repos page's latest-perception probe 404s on every
// visit (expected-state noise in the log) and the probe status stays blank even though the
// designs exist. The Result mirrors RunPerception's summary shape (agent.go:126-131):
// drafts maps kind → the seeded design ids.
func seedVolumePerception(st *store.Store, repoIDs map[string]int64) error {
	for _, repoID := range repoIDs {
		drafts := map[string][]int64{}
		var enums []model.EnumDesign
		if err := st.DB().Where("repo_id = ?", repoID).Find(&enums).Error; err != nil {
			return err
		}
		for _, e := range enums {
			drafts["enum"] = append(drafts["enum"], e.ID)
		}
		var dbs []model.DatabaseDesign
		if err := st.DB().Where("repo_id = ?", repoID).Find(&dbs).Error; err != nil {
			return err
		}
		for _, d := range dbs {
			drafts["database"] = append(drafts["database"], d.ID)
		}
		kinds := "enum,database"
		result, _ := json.Marshal(map[string]any{
			"repo_id": repoID, "kinds": kinds, "model_calls": 6, "tool_calls": 14, "drafts": drafts,
		})
		task := &model.PerceptionTask{
			RepoID: repoID, Kinds: kinds, Status: "done", Result: string(result),
			CreatedAt: at(11, 2), StartedAt: at(11, 2), FinishedAt: at(11, 2),
		}
		if err := st.DB().Create(task).Error; err != nil {
			return err
		}
	}
	return nil
}

// seedVolumeChat lands two pm-side chat histories so /chat is not bare on first login.
func seedVolumeChat(st *store.Store, ids map[string]int64, b *seedContent) {
	pm := ids["pm@jiade.demo"]
	for i, s := range b.volChat {
		sess := &model.ChatSession{UserID: pm, Title: s.Title, Summary: s.Summary, CreatedAt: at(11, 17+i)}
		if err := st.DB().Create(sess).Error; err != nil {
			continue
		}
		for j, m := range s.Msgs {
			msg := &model.ChatMessage{SessionID: sess.ID, Role: m[0], Content: m[1],
				CreatedAt: at(11, 17+i).Add(time.Duration(j) * time.Minute)}
			if err := st.DB().Create(msg).Error; err == nil {
				sess.LastMessageID = msg.ID
			}
		}
		_ = st.DB().Model(sess).Update("last_message_id", sess.LastMessageID).Error
	}
}

// shardRepoID resolves the repo id of shards[i] (node outputs reference repo ids).
func shardRepoID(fx *volFeatureSeed, i int, repoIDs map[string]int64) int64 {
	if i < len(fx.Shards) {
		return repoIDs[fx.Shards[i].Repo]
	}
	return 0
}

// stepOf / prevNode / featureStatesUpTo: WorkflowSteps helpers for the run forger.
func stepOf(node string) int {
	for _, s := range model.WorkflowSteps {
		if s.NodeID == node {
			return s.Step
		}
	}
	return 0
}
func prevNode(node string) string {
	for _, s := range model.WorkflowSteps {
		if s.NodeID == node {
			if s.Step > 1 {
				for _, p := range model.WorkflowSteps {
					if p.Step == s.Step-1 {
						return p.NodeID
					}
				}
			}
		}
	}
	return ""
}

// featureStatesUpTo maps a parked node to the feature states its PASSED gates grant
// (NodeAdvancesState): B4→specified, B5→planned, B6→in_test, B7→accepted, B8→accepted+.
func featureStatesUpTo(node string) []string {
	switch node {
	case "B4":
		return []string{"specified"}
	case "B5":
		return []string{"specified", "planned"}
	case "B6":
		return []string{"specified", "planned", "in_test"}
	case "B7", "B8":
		return []string{"specified", "planned", "in_test", "accepted"}
	}
	return nil
}
