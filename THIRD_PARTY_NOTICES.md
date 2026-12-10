# Third-Party Notices

Sentia includes third-party components. The table below lists key components found in this repository and the license families verified from the local Go module cache, installed npm package metadata and license files, or files vendored in this repository. Copyright holders are not reproduced here; refer to each component's own license text.

This document is informational, is not legal advice, and is not a complete compliance determination. `Verify before release` means no license file or license statement could be verified from those sources.

| Component | Version / source in repository | License family | Basis |
| --- | --- | --- | --- |
| Claude Agent SDK for Go (`github.com/ProjAnvil/claude-agent-sdk-golang`) | v0.2.176 | MIT | Go module cache `LICENSE` |
| woca engine (`github.com/projanvil/woca/engine`) | v0.2.4 | MIT | Go module cache `LICENSE` |
| kbcli engine (`github.com/ProjAnvil/kbcli/engine`) | v0.8.0 | MIT | Go module cache `LICENSE` |
| Knot (`github.com/ProjAnvil/knot/backend`, `github.com/ProjAnvil/knot/models`) | v0.1.1, v1.1.1 | MIT | Go module cache `LICENSE` in each module |
| langchain-golang (`github.com/projanvil/langchain-golang`) | v0.16.2 | MIT | Go module cache `LICENSE` |
| Vectra (`github.com/projanvil/vectra`) | v0.14.4 | MIT | Go module cache `LICENSE` |
| Fiber (`github.com/gofiber/fiber/v2`) | v2.52.16 | MIT | Go module cache `LICENSE` |
| GORM (`gorm.io/gorm`) | v1.31.2 | MIT | Go module cache `LICENSE` |
| ncruces SQLite and GORM adapter (`github.com/ncruces/go-sqlite3`, `github.com/ncruces/go-sqlite3/gormlite`) | v0.23.1 | MIT | Go module cache `LICENSE` in each module |
| go-git (`github.com/go-git/go-git/v5`) | v5.19.3 | Apache-2.0 | Go module cache `LICENSE` |
| MySQL driver (`github.com/go-sql-driver/mysql`) | v1.10.1 | MPL-2.0 | Go module cache `LICENSE` |
| PostgreSQL driver (`github.com/lib/pq`) | v1.12.3 | MIT | Go module cache `LICENSE.md` |
| MCP Go (`github.com/mark3labs/mcp-go`) | v1.5.0 | MIT | Go module cache `LICENSE` |
| wazero (`github.com/tetratelabs/wazero`) | v1.12.0 | Apache-2.0 | Go module cache `LICENSE` and `NOTICE` |
| langgraphgo (`github.com/smallnest/langgraphgo`) | v0.8.5 | MIT | Go module cache `LICENSE` |
| PDF reader (`github.com/ledongthuc/pdf`) | v0.0.0-20261020125853-5e46805f718e | BSD-3-Clause | Go module cache `LICENSE` |
| SCV engine (`github.com/ProjAnvil/scv/engine`) | v0.14.4 | Verify before release | No license file found in the module cache |
| sqlite-vec Go bindings (`github.com/asg017/sqlite-vec-go-bindings`) | v0.1.6 | Verify before release | No license file or license statement found in the module cache |
| pdfcpu (`github.com/pdfcpu/pdfcpu`) | v0.16.4 | Apache-2.0 | Go module cache `LICENSE.txt` |
| excelize (`github.com/xuri/excelize/v2`) | v2.11.1 | BSD-3-Clause | Go module cache `LICENSE` |
| rembed (`github.com/rostamlabs/rembed`) | v0.3.1-0.20260826212454-19d673b357bd | Apache-2.0 | Go module cache `LICENSE` |
| Vditor | 4.0.1 | MIT | `web/node_modules/vditor/package.json` and `LICENSE` |
| highlight.js | 11.7.0, vendored under Vditor `dist` | BSD-3-Clause | Header of the vendored `highlight.min.js` in `web/public/vditor/dist/js/highlight.js/` |
| PDF.js cmaps | from pdfjs-dist 6.5.438 | Apache-2.0 | `web/node_modules/pdfjs-dist/package.json` and `LICENSE`; copied by `web/scripts/copy-cmaps.mjs` |
| Vue | 3.5.45 | MIT | `web/node_modules/vue/package.json` and `LICENSE` |
| Pinia | 2.3.1 | MIT | `web/node_modules/pinia/package.json` and `LICENSE` |
| Vue Router | 4.6.4 | MIT | `web/node_modules/vue-router/package.json` and `LICENSE` |
| axios | 1.21.0 | MIT | `web/node_modules/axios/package.json` and `LICENSE` |
| mermaid | 12.3.0 | MIT | `web/node_modules/mermaid/package.json` and `LICENSE` |
| Monaco Editor | 0.52.2 | MIT | `web/node_modules/monaco-editor/package.json` and `LICENSE` |
| shiki | 4.6.0 | MIT | `web/node_modules/shiki/package.json` and `LICENSE` |
| vue-i18n | 11.4.18 | MIT | `web/node_modules/vue-i18n/package.json` and `LICENSE` |
| vue-pdf-embed | 2.1.7 | MIT | `web/node_modules/vue-pdf-embed/package.json` and `LICENSE` |
| docx-preview | 0.4.1 | Apache-2.0 | `web/node_modules/docx-preview/package.json` and `LICENSE` |
| Cobra | 1.10.2 | Apache-2.0 | Go module cache `LICENSE.txt` |
| pflag | 1.0.10 | BSD-3-Clause | Go module cache `LICENSE` |
| mousetrap | 1.1.0 | Apache-2.0 | Go module cache `LICENSE` |
| SheetJS xlsx | 0.20.3 | Apache-2.0 | `web/node_modules/xlsx/package.json` and `LICENSE` |

Transitive dependencies not listed above and components with unverified licenses should be reviewed before release. Where an installed component ships its own license text, that text remains authoritative.
