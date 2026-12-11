package knotapi

import (
	"strings"
	"testing"

	knotmodels "github.com/ProjAnvil/knot/models"
	_ "github.com/ncruces/go-sqlite3/driver" // Register the sqlite3 driver
	_ "github.com/ncruces/go-sqlite3/embed"  // Embed the SQLite WASM binary
	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"sentia/internal/model"
)

// openLegacyDB builds a temp SQLite with the legacy schema (apis + repos), simulating an old DB awaiting migration.
func openLegacyDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(gormlite.Open(t.TempDir()+"/legacy.db"), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&legacyAPI{}, &model.Repo{}); err != nil {
		t.Fatal(err)
	}
	return db
}

const testReqSchema = `{"type":"object","required":["order_no"],"properties":{` +
	`"order_no":{"type":"string","description":"订单号"},` +
	`"amount":{"type":"integer"},` +
	`"extra":{"type":"object","properties":{"channel":{"type":"string"}}}}}`

// seedLegacy inserts 2 legacy API rows with schemas.
func seedLegacy(t *testing.T, db *gorm.DB) {
	t.Helper()
	repos := []model.Repo{
		{ID: 1, ProjectID: 1, Name: "payment"},
		{ID: 2, ProjectID: 1, Name: "core-banking"},
	}
	if err := db.Create(&repos).Error; err != nil {
		t.Fatal(err)
	}
	legacy := []legacyAPI{
		{
			ID: 101, RepoID: 1, Name: "支付回调", Type: "http", GroupPath: "支付/回调",
			Method: "post", Path: "/api/v1/payments/callback", DocMarkdown: "渠道回调，幂等处理。",
			RequestSchema:  testReqSchema,
			ResponseSchema: `{"type":"object","properties":{"payment_id":{"type":"string"}}}`,
			Example:        `{"payment_id":"p1"}`,
		},
		{
			ID: 102, RepoID: 2, Name: "查询余额", Type: "rpc",
			Method: "", Path: "/core.Balance/Get",
		},
	}
	if err := db.Create(&legacy).Error; err != nil {
		t.Fatal(err)
	}
}

func TestSchemaToParamNodes(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		wantNil bool
		check   func(t *testing.T, nodes []knotmodels.ParamNode)
	}{
		{"空文本", "", true, nil},
		{"空对象", "{}", true, nil},
		{
			name: "非法 JSON 保留原文",
			raw:  `not-json{{{`,
			check: func(t *testing.T, nodes []knotmodels.ParamNode) {
				if len(nodes) != 1 || nodes[0].Name != "body" || nodes[0].Description == nil {
					t.Fatalf("on parse failure, should return a single root body node with the original description: %+v", nodes)
				}
				if *nodes[0].Description != `not-json{{{` {
					t.Fatalf("description should keep the original text, got %q", *nodes[0].Description)
				}
			},
		},
		{
			name: "嵌套 object + required + integer→number",
			raw:  testReqSchema,
			check: func(t *testing.T, nodes []knotmodels.ParamNode) {
				if len(nodes) != 1 {
					t.Fatalf("should be a single root node, got %d", len(nodes))
				}
				root := nodes[0]
				if root.Name != "body" || root.Type != "object" {
					t.Fatalf("root should be body/object, got %s/%s", root.Name, root.Type)
				}
				byName := map[string]knotmodels.ParamNode{}
				for _, c := range root.Children {
					byName[c.Name] = c
				}
				if len(byName) != 3 {
					t.Fatalf("should have 3 child nodes, got %d: %v", len(byName), byName)
				}
				if n := byName["amount"]; n.Type != "number" {
					t.Fatalf("integer should map to number, got %s", n.Type)
				}
				if n := byName["order_no"]; !n.Required || n.Description == nil || *n.Description != "订单号" {
					t.Fatalf("order_no should be required and carry description: %+v", n)
				}
				extra := byName["extra"]
				if extra.Type != "object" || len(extra.Children) != 1 || extra.Children[0].Name != "channel" {
					t.Fatalf("extra should be object and contain a channel child node: %+v", extra)
				}
			},
		},
		{
			name: "array 元素为标量",
			raw:  `{"type":"array","items":{"type":"string"}}`,
			check: func(t *testing.T, nodes []knotmodels.ParamNode) {
				root := nodes[0]
				if root.Type != "array" || len(root.Children) != 1 ||
					root.Children[0].Name != "item" || root.Children[0].Type != "string" {
					t.Fatalf("array scalar element should be an item/string child node: %+v", root)
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := schemaToParamNodes(tt.raw)
			if tt.wantNil {
				if got != nil {
					t.Fatalf("should return nil, got %+v", got)
				}
				return
			}
			tt.check(t, got)
		})
	}
}

func TestMigrateLegacyAPIs(t *testing.T) {
	db := openLegacyDB(t)
	seedLegacy(t, db)

	// Build the engine (knot_ table creation) then run the migration.
	if _, err := New(db); err != nil {
		t.Fatal(err)
	}
	if err := MigrateLegacyAPIs(db); err != nil {
		t.Fatal(err)
	}

	// Row-count assertions
	var apiN, groupN, paramN int64
	db.Table("knot_apis").Count(&apiN)
	db.Table("knot_groups").Count(&groupN)
	db.Table("knot_parameters").Count(&paramN)
	// api1: request tree body+3+1=5 rows, response tree body+1=2 rows; api2 has no params
	if apiN != 2 || groupN != 2 || paramN != 7 {
		t.Fatalf("row count mismatch: apis=%d groups=%d params=%d (want 2/2/7)", apiN, groupN, paramN)
	}

	// Field-mapping assertions (api1: http→HTTP, post→POST, path→endpoint, Note joins 3 segments)
	var api1 knotmodels.API
	if err := db.Preload("Group").Where("name = ?", "支付回调").First(&api1).Error; err != nil {
		t.Fatal(err)
	}
	if api1.Type != "HTTP" || api1.Method != "POST" || api1.Endpoint != "/api/v1/payments/callback" {
		t.Fatalf("field mapping mismatch: %+v", api1)
	}
	if api1.Group == nil || api1.Group.Name != "payment" {
		t.Fatalf("group should be payment, named after the repo: %+v", api1.Group)
	}
	if api1.Note == nil {
		t.Fatal("Note should not be empty")
	}
	note := *api1.Note
	if !strings.HasPrefix(note, "分组: 支付/回调\n") {
		t.Fatalf("Note first line should be the group line, got %q", note)
	}
	if !strings.Contains(note, "渠道回调，幂等处理。") || !strings.Contains(note, "示例:\n{\"payment_id\":\"p1\"}") {
		t.Fatalf("Note should contain the docs and examples sections, got %q", note)
	}

	// Param-tree assertions: request root body has no parent; child nodes' ParentID correctly attached
	var reqParams []knotmodels.Parameter
	db.Where("api_id = ? AND param_type = ?", api1.ID, "request").Order("id").Find(&reqParams)
	if len(reqParams) != 5 {
		t.Fatalf("request params should be 5 rows, got %d", len(reqParams))
	}
	root := reqParams[0]
	if root.Name != "body" || root.ParentID != nil || root.Type != "object" || root.Order != 0 {
		t.Fatalf("request root node mismatch: %+v", root)
	}
	children := 0
	extraID := uint(0)
	for _, p := range reqParams[1:] {
		if p.ParentID == nil {
			t.Fatalf("child node %s lacks ParentID", p.Name)
		}
		if *p.ParentID == root.ID {
			children++
		}
		if p.Name == "extra" {
			extraID = p.ID
		}
	}
	if children != 3 { // Level 1: order_no + amount + extra
		t.Fatalf("direct children under root should be 3, got %d", children)
	}
	// Level 2: extra.channel attached under extra
	var channel knotmodels.Parameter
	if err := db.Where("api_id = ? AND param_type = ? AND name = ?", api1.ID, "request", "channel").
		First(&channel).Error; err != nil || channel.ParentID == nil || *channel.ParentID != extraID {
		t.Fatalf("channel should hang under extra: %+v", channel)
	}
	var orderNo knotmodels.Parameter
	if err := db.Where("api_id = ? AND param_type = ? AND name = ?", api1.ID, "request", "order_no").
		First(&orderNo).Error; err != nil || !orderNo.Required {
		t.Fatal("order_no should be required=true")
	}
	// response tree has ParamType=response
	var respRoot knotmodels.Parameter
	if err := db.Where("api_id = ? AND param_type = ?", api1.ID, "response").Order("id").First(&respRoot).Error; err != nil {
		t.Fatal(err)
	}
	if respRoot.Name != "body" {
		t.Fatalf("response root should be body, got %s", respRoot.Name)
	}

	// api2: rpc→RPC, no Note, no params
	var api2 knotmodels.API
	if err := db.Preload("Group").Where("name = ?", "查询余额").First(&api2).Error; err != nil {
		t.Fatal(err)
	}
	if api2.Type != "RPC" || api2.Note != nil {
		t.Fatalf("rpc mapping mismatch: type=%s note=%v", api2.Type, api2.Note)
	}
	var api2Params int64
	db.Model(&knotmodels.Parameter{}).Where("api_id = ?", api2.ID).Count(&api2Params)
	if api2Params != 0 {
		t.Fatalf("api2 without a schema should produce no params, got %d", api2Params)
	}

	// Idempotent: running again does not re-migrate
	if err := MigrateLegacyAPIs(db); err != nil {
		t.Fatal(err)
	}
	db.Table("knot_apis").Count(&apiN)
	db.Table("knot_parameters").Count(&paramN)
	if apiN != 2 || paramN != 7 {
		t.Fatalf("after rerun, row count should stay unchanged, got apis=%d params=%d", apiN, paramN)
	}

	// When the Knot side already has data: skip even if the legacy table gains rows
	if err := db.Create(&legacyAPI{ID: 103, RepoID: 1, Name: "新 legacy", Type: "http", Path: "/x"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := MigrateLegacyAPIs(db); err != nil {
		t.Fatal(err)
	}
	db.Table("knot_apis").Count(&apiN)
	if apiN != 2 {
		t.Fatalf("knot already has data, migration should be skipped, got apis=%d", apiN)
	}
}

func TestMigrateLegacyAPIsSkipsWithoutLegacyTable(t *testing.T) {
	// Fresh DB: no apis table → skip directly, no error
	db, err := gorm.Open(gormlite.Open(t.TempDir()+"/fresh.db"), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(db); err != nil {
		t.Fatal(err)
	}
	if err := MigrateLegacyAPIs(db); err != nil {
		t.Fatalf("when the old table is missing, should skip: %v", err)
	}
	var n int64
	db.Table("knot_apis").Count(&n)
	if n != 0 {
		t.Fatalf("should have no data, got %d", n)
	}
}

func TestListSearchCountAPIs(t *testing.T) {
	db := openLegacyDB(t)
	seedLegacy(t, db)
	if _, err := New(db); err != nil {
		t.Fatal(err)
	}
	if err := MigrateLegacyAPIs(db); err != nil {
		t.Fatal(err)
	}

	all, err := ListAPIs(db, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Fatalf("ListAPIs should return 2 rows, got %d", len(all))
	}
	for _, a := range all {
		if a.GroupName == "" {
			t.Fatalf("should carry the group name: %+v", a)
		}
	}

	pay, err := ListAPIs(db, "payment")
	if err != nil {
		t.Fatal(err)
	}
	if len(pay) != 1 || pay[0].GroupName != "payment" || pay[0].Name != "支付回调" {
		t.Fatalf("filter by group mismatch: %+v", pay)
	}

	hit, err := SearchAPIs(db, "回调")
	if err != nil {
		t.Fatal(err)
	}
	if len(hit) != 1 || hit[0].Endpoint != "/api/v1/payments/callback" {
		t.Fatalf("search mismatch: %+v", hit)
	}

	if n, _ := CountAPIs(db); n != 2 {
		t.Fatalf("CountAPIs should be 2, got %d", n)
	}
}

func TestGetOrCreateGroup(t *testing.T) {
	db := openLegacyDB(t)
	if _, err := New(db); err != nil {
		t.Fatal(err)
	}
	g1, err := GetOrCreateGroup(db, "payment")
	if err != nil {
		t.Fatal(err)
	}
	g2, err := GetOrCreateGroup(db, "payment")
	if err != nil {
		t.Fatal(err)
	}
	if g1.ID != g2.ID {
		t.Fatalf("same-name group should be reused: %d vs %d", g1.ID, g2.ID)
	}
	var n int64
	db.Table("knot_groups").Count(&n)
	if n != 1 {
		t.Fatalf("there should be only 1 group, got %d", n)
	}
}

func TestImportLegacyAPIDemoPath(t *testing.T) {
	// demo seed path: writes Knot tables directly through the unified mapping, using knot ids for indices
	db := openLegacyDB(t)
	if _, err := New(db); err != nil {
		t.Fatal(err)
	}
	a, err := ImportLegacyAPI(db, LegacyAPIInput{
		GroupName: "payment", Name: "创建支付单", Method: "POST", Endpoint: "/api/v1/payments",
		Type: "http", GroupPath: "支付", Doc: "收单主流程。",
		RequestSchema:  `{"type":"object","properties":{"amount":{"type":"number"}}}`,
		ResponseSchema: `{"type":"object"}`,
		Order:          0,
	})
	if err != nil {
		t.Fatal(err)
	}
	if a.ID == 0 || a.Type != "HTTP" {
		t.Fatalf("write result mismatch: %+v", a)
	}
	var params int64
	db.Model(&knotmodels.Parameter{}).Where("api_id = ?", a.ID).Count(&params)
	if params != 3 { // request body+amount; response only body
		t.Fatalf("param row count mismatch, got %d", params)
	}
}
