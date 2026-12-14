// SDD (Spec-Driven Development) templates, aligned with the official GitHub Spec Kit template structure.
// Reference: github.com/spec-kit templates/spec-template.md, plan-template.md, tasks-template.md.
package store

import "sentia/internal/model"

const sddSpecTemplate = `# Feature Specification: {{feature_title}}

**Created**: {{date}}
**Status**: {{status}}
**Input**: {{input}}

## User Scenarios & Testing *(mandatory)*

{{user_stories}}

### Edge Cases

{{edge_cases}}

## Requirements *(mandatory)*

### Functional Requirements

{{fr_list}}

### Key Entities *(include if feature involves data)*

{{entities}}

## Success Criteria *(mandatory)*

### Measurable Outcomes

{{sc_list}}

## Assumptions

{{assumptions}}
`

const sddPlanTemplate = `# Implementation Plan: {{feature_title}}

**Date**: {{date}} | **Spec**: Spec v{{spec_version}}

## Summary

{{summary}}

## Technical Context

**Language/Version**: {{tech_language}}
**Primary Dependencies**: {{tech_dependencies}}
**Storage**: {{tech_storage}}
**Testing**: {{tech_testing}}
**Target Platform**: {{tech_platform}}
**Project Type**: {{tech_project_type}}
**Performance Goals**: {{tech_performance}}
**Constraints**: {{tech_constraints}}
**Scale/Scope**: {{tech_scale}}

## Constitution Check

- [ ] 简洁性：方案是否用了最少组件
- [ ] 反过度抽象：是否直接使用框架/库原生能力
- [ ] 契约先行：接口契约是否已定义并有对应测试

## Project Structure

### Documentation (this feature)

` + "```text" + `
feature #{{feature_id}}/
├── spec.md          # Spec v{{spec_version}}（B4 产出）
├── plan.md          # 本文件（B5 产出）
└── testcases.md     # 用例集（B6 产出）
` + "```" + `

### Source Code (repository root)

` + "```text" + `
{{source_tree}}
` + "```" + `

**Structure Decision**: {{structure_decision}}

## Complexity Tracking

> 仅当 Constitution Check 有未通过的项时填写

| Violation | Why Needed | Simpler Alternative Rejected Because |
|-----------|------------|-------------------------------------|
{{complexity_rows}}

## Tasks

**Format**: [T-ID] [P?] [US-n] Description —— [P] 可并行，[US-n] 所属用户故事

{{tasks}}

## 依赖关系

{{deps}}

## 估点

{{estimates}}
`

const sddTestcaseTemplate = `# Test Case: {{requirement_title}}

**Story**: {{us_id}} | **Requirement**: {{fr_id}} | **Priority**: {{priority}}

## Acceptance Scenario

- **Given** {{given}}
- **When** {{when}}
- **Then** {{expected}}

## 执行环境

{{env_runtime}}
`

var sddReleaseTemplate = `# Release {{version}}

**Feature**: {{feature_title}} | **Date**: {{date}}

## Summary

{{summary}}

## Changes

{{changes}}

## 追溯

{{traceability}}

## 发布清单 / Deployment checklist

逐项填写或明确留空。分批放量，每批达到健康指标后再继续；异常立即停止并恢复。
Fill in each item or explicitly leave it blank. Check health between waves; stop and recover on regressions.

` + (model.Release{}).ChecklistMarkdown()

// SDDPerceptionTemplate: the built-in version of the perception agent system prompt (Task 9; exported so
// internal/perception can fall back on unseeded databases). Runtime blocks (repo/kinds/tool inventory)
// are appended by perception.systemPrompt; only the generic work instructions live here.
const SDDPerceptionTemplate = `# 感知任务：设计物料提取

你是代码库感知 agent。目标：阅读指定仓库的代码，感知并产出三类设计物料草稿（enum 枚举 / database 库表 / redis_key 缓存 key），每类发现经写工具落草稿，供人工在 Web 界面确认。

## 作业流程

1. 先调文件清单工具浏览仓库结构，结合上下文总览/知识库文档定位业务代码（models/、constants/、dao/、cache/ 等）。
2. 逐个读取相关文件（行窗口读取，offset/limit 分段），收敛证据：枚举定义、表结构（DDL/ORM 模型）、Redis key 的用法（key 模式、TTL、值结构、序列化）。
3. 每确认一个发现，立即调 design_upsert_draft 写入草稿（每类至少覆盖一个真实发现；同类多个发现多次调用；实际调用名带命名空间前缀，见下方工具清单）。
4. 写入前可先调 design_list_drafts 查看已有草稿，避免同键重复写入（同键 upsert 会原地替换草稿内容）。

## design_upsert_draft 的三类 payload 结构（按 kind 取自然键与内容字段）

- kind=enum：code（自然键，代码中的枚举名）、name（中文名）、description（业务含义）、values_json（取值数组，如 [{"value":0,"label":"待支付"}]）。
- kind=database：name（自然键，库名/领域名）、description、tables_json（表结构快照，如 {"orders":{"cols":[{"name":"id","type":"bigint"}]}}）。
- kind=redis_key：key_pattern（自然键，如 order:{id}:status）、ttl、value_struct（值结构 JSON）、serialization（json/protobuf 等）、scenario（使用场景）。

## 停止条件

- 目标 kinds 各有至少一个草稿写入，或经充分检索确认该类无真实发现（明确说明）；
- 证据不足时不要臆造：只落有代码依据的发现；
- 完成后直接输出总结（发现了什么、写了哪些草稿、有什么存疑），不再调用工具。
`

// sddRequirementTemplate: the B1 requirement-distillation prompt (template-mgmt spec
// 2026-11-20 §D7). It carries ONLY the prompt text — the structured-output JSON schema
// stays in code (llmParsePRD) so a broken template can never kill structured parsing;
// the rule fallback is unaffected. The rendered prompt is sent with the PRD shard as
// the user message; the model must answer in the schema's shape (title/description/
// ambiguity entries).
const sddRequirementTemplate = `You are the requirements analyst. Split the PRD below into requirement entries.

Rules:
- One entry per testable requirement (functional or non-functional); keep granularity
  suitable for later spec/plan sharding by service.
- For each entry write: a short imperative title, a one-to-three sentence description,
  and an ambiguity note.
- Record ambiguity (open questions, TBDs, undefined ranges, conflicting statements) in
  the ambiguity field; use an empty string when the entry is unambiguous.
- Do not invent requirements the PRD does not state; do not drop constraints.`
