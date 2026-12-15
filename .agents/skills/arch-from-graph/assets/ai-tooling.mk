# ==============================================================================
# PPAC AI tooling — Graphify (knowledge graph) và Archify (sơ đồ từ spec JSON)
# Dùng: thêm vào Makefile của repo
#   include .agents/skills/arch-from-graph/assets/ai-tooling.mk
# Nguồn: system-design-ppac/ai-agent/skills/arch-from-graph (cài bằng install.cjs, không sửa bản chép).
# Biến và target có tiền tố AI_/ai-, graph-, arch- để không đè cấu hình của Makefile chính.
# ==============================================================================

AI_GRAPHIFY     ?= graphify
AI_ARCHIFY_DIR  ?= $(firstword $(wildcard .agents/skills/archify $(HOME)/.agents/skills/archify $(HOME)/.claude/skills/archify))
AI_ARCHIFY      ?= node $(AI_ARCHIFY_DIR)/bin/archify.mjs
AI_CLAUDE       ?= claude
# Output của graphify theo chuẩn PPAC; export để mọi lệnh graphify (kể cả trong phiên claude của arch-*) dùng chung.
AI_GRAPH_OUT    ?= .graphify-out
export GRAPHIFY_OUT := $(AI_GRAPH_OUT)
AI_GRAPH        ?= $(AI_GRAPH_OUT)/graph.json
AI_SPEC_DIR     ?= docs/architecture/specs
# HTML đã render (commit cùng spec); .archify/ là thư mục nháp của archify (gitignore).
AI_ARCH_DIR     ?= docs/architecture/diagrams
AI_ARCH_WORK    ?= .archify
AI_LABEL        ?= $(notdir $(CURDIR))

# Công cụ mà phiên Claude Code không tương tác sau `make arch-*` được dùng.
AI_CLAUDE_TOOLS ?= Read Write Edit Glob Grep "Bash(graphify:*)" "Bash(node:*)" "Bash(rg:*)" "Bash(mkdir:*)"

##@ AI tooling

.PHONY: ai-doctor
ai-doctor: ## Kiểm tra graphify, archify, claude đã cài
	@command -v $(AI_GRAPHIFY) >/dev/null && echo "graphify: $$($(AI_GRAPHIFY) --version 2>&1 | head -1)" || echo "graphify: THIẾU (uv tool install graphifyy — xem .agents/ppac-skills.lock.json)"
	@test -n "$(AI_ARCHIFY_DIR)" && echo "archify:  $(AI_ARCHIFY_DIR)" || echo "archify:  THIẾU (node <system-design-ppac>/ai-agent/skills/install.cjs --tools archify)"
	@command -v $(AI_CLAUDE) >/dev/null && echo "claude:   $$(command -v $(AI_CLAUDE))" || echo "claude:   THIẾU (chỉ cần cho arch-current/arch-plan/arch-sequence)"
	@test -z "$(AI_ARCHIFY_DIR)" || $(AI_ARCHIFY) doctor

##@ Graphify (knowledge graph, AST tại máy — không cần API key)

.PHONY: graph-build graph-update graph-query graph-path graph-affected graph-explain graph-gods graph-tree graph-clean
graph-build: ## Dựng lại toàn bộ graph + graph.html
	$(AI_GRAPHIFY) extract . --code-only
	$(AI_GRAPHIFY) cluster-only . --no-label
	$(AI_GRAPHIFY) export html --graph $(AI_GRAPH)

graph-update: ## Cập nhật tăng dần sau khi code đổi
	$(AI_GRAPHIFY) update .

graph-query: ## Hỏi graph: make graph-query Q="auth middleware"
	@test -n "$(Q)" || { echo 'usage: make graph-query Q="<câu hỏi>"'; exit 2; }
	$(AI_GRAPHIFY) query "$(Q)" --budget 1500 --graph $(AI_GRAPH)

graph-path: ## Đường đi ngắn nhất: make graph-path FROM="A" TO="B"
	@test -n "$(FROM)" && test -n "$(TO)" || { echo 'usage: make graph-path FROM="<node>" TO="<node>"'; exit 2; }
	$(AI_GRAPHIFY) path "$(FROM)" "$(TO)" --graph $(AI_GRAPH)

graph-affected: ## Phạm vi ảnh hưởng: make graph-affected SYM="<symbol>"
	@test -n "$(SYM)" || { echo 'usage: make graph-affected SYM="<symbol>"'; exit 2; }
	$(AI_GRAPHIFY) affected "$(SYM)" --depth 2 --graph $(AI_GRAPH)

graph-explain: ## Giải thích một node: make graph-explain NODE="<node>"
	@test -n "$(NODE)" || { echo 'usage: make graph-explain NODE="<node>"'; exit 2; }
	$(AI_GRAPHIFY) explain "$(NODE)" --graph $(AI_GRAPH)

graph-gods: ## Các node kết nối nhiều nhất
	$(AI_GRAPHIFY) god-nodes --graph $(AI_GRAPH)

graph-tree: ## Cây D3 thu gọn được -> .graphify-out/GRAPH_TREE.html
	$(AI_GRAPHIFY) tree --graph $(AI_GRAPH) --label $(AI_LABEL)

graph-clean: ## Xóa .graphify-out/
	rm -rf $(AI_GRAPH_OUT)

##@ Archify (sơ đồ từ spec JSON)

.PHONY: arch-doctor arch-guide arch-examples arch-validate arch-render arch-finalize arch-all arch-preview arch-clean arch-tidy
arch-doctor: ## Kiểm tra renderer của archify
	$(AI_ARCHIFY) doctor

arch-guide: ## Gợi ý loại sơ đồ: make arch-guide S="luồng đăng nhập"
	$(AI_ARCHIFY) guide "$(S)"

arch-examples: ## Liệt kê ví dụ/mẫu của archify
	$(AI_ARCHIFY) examples

# Tự đọc diagram_type từ $(AI_SPEC_DIR)/$(NAME).json khi không truyền TYPE
define ai_resolve_arch_type
$$(if [ -n "$(TYPE)" ]; then echo "$(TYPE)"; else node -e 'console.log(JSON.parse(require("fs").readFileSync(process.argv[1],"utf8")).diagram_type)' "$(AI_SPEC_DIR)/$(NAME).json"; fi)
endef

arch-validate: ## Kiểm tra spec: make arch-validate NAME=<tên> [TYPE=<loại>]
	@test -n "$(NAME)" || { echo 'usage: make arch-validate NAME=<tên> [TYPE=<loại>]'; exit 2; }
	@t="$(call ai_resolve_arch_type)"; \
	$(AI_ARCHIFY) validate "$$t" $(AI_SPEC_DIR)/$(NAME).json --quality showcase --repo-root .

arch-render: ## Render spec ra HTML: make arch-render NAME=<tên> [TYPE=<loại>]
	@test -n "$(NAME)" || { echo 'usage: make arch-render NAME=<tên> [TYPE=<loại>]'; exit 2; }
	@mkdir -p $(AI_ARCH_DIR)
	@t="$(call ai_resolve_arch_type)"; \
	$(AI_ARCHIFY) render "$$t" $(AI_SPEC_DIR)/$(NAME).json $(AI_ARCH_DIR)/$(NAME).html --repo-root .

arch-finalize: ## Kiểm tra + kiểm tra trình duyệt + xuất: make arch-finalize NAME=<tên> [TYPE=<loại>]
	@test -n "$(NAME)" || { echo 'usage: make arch-finalize NAME=<tên> [TYPE=<loại>]'; exit 2; }
	@mkdir -p $(AI_ARCH_DIR)
	@t="$(call ai_resolve_arch_type)"; \
	checks=$$(mktemp -d); \
	if $(AI_ARCHIFY) finalize "$$t" $(AI_SPEC_DIR)/$(NAME).json $(AI_ARCH_DIR)/$(NAME).html --quality showcase --repo-root . --out-dir "$$checks"; then \
	  rm -rf "$$checks" $(AI_ARCH_DIR)/$(NAME).delivery*.json; \
	else \
	  rm -f $(AI_ARCH_DIR)/$(NAME).delivery*.json; echo "finalize lỗi; bằng chứng giữ ở $$checks"; exit 1; \
	fi

arch-all: ## Finalize mọi spec *.json trong docs/architecture/specs/
	@for f in $(AI_SPEC_DIR)/*.json; do \
	  [ -e "$$f" ] || continue; \
	  name=$$(basename "$$f" .json); \
	  $(MAKE) --no-print-directory arch-finalize NAME="$$name"; \
	done

arch-preview: ## Xem trực tiếp khi sửa spec: make arch-preview NAME=<tên> [TYPE=<loại>]
	@test -n "$(NAME)" || { echo 'usage: make arch-preview NAME=<tên> [TYPE=<loại>]'; exit 2; }
	@t="$(call ai_resolve_arch_type)"; \
	$(AI_ARCHIFY) preview "$$t" $(AI_SPEC_DIR)/$(NAME).json $(AI_ARCH_DIR)/$(NAME).html --repo-root .

arch-clean: ## Xóa thư mục nháp .archify/ (spec và HTML đã commit giữ nguyên)
	rm -rf $(AI_ARCH_WORK)

# Thư mục HTML được commit: chỉ bỏ sản phẩm phụ của finalize, không đụng file khác.
arch-tidy:
	@rm -rf $(AI_ARCH_DIR)/.checks $(AI_ARCH_DIR)/*.delivery*.json

##@ Sơ đồ dựa trên mã nguồn (Claude Code + arch-from-graph + archify)

# $(1)=loại sơ đồ, $(2)=tên, $(3)=nội dung yêu cầu
define ai_claude_diagram
	@test -f $(AI_GRAPH) || $(MAKE) --no-print-directory graph-build
	@mkdir -p $(AI_ARCH_DIR) $(AI_SPEC_DIR) $(AI_ARCH_WORK)
	$(AI_CLAUDE) -p --allowedTools $(AI_CLAUDE_TOOLS) -- "A diagram is explicitly requested via make. Follow .agents/skills/arch-from-graph/SKILL.md to collect evidence from $(AI_GRAPH) and source files, and $(AI_ARCHIFY_DIR)/SKILL.md to author and render (archify CLI: $(AI_ARCHIFY)). Diagram type: $(1). Request: $(3). Write the candidate spec to $(AI_SPEC_DIR)/$(2).json and finalize to $(AI_ARCH_DIR)/$(2).html with --quality showcase --repo-root . --out-dir $(AI_ARCH_WORK)/checks. Use $(AI_ARCH_WORK)/ for any scratch files. Do not edit source code. Report the HTML path, evidence files used and any assumed items."
	@$(MAKE) --no-print-directory arch-tidy
endef

.PHONY: arch-current arch-plan arch-sequence
arch-current: ## Kiến trúc hiện tại: make arch-current TOPIC="..." NAME=<tên>
	@test -n "$(TOPIC)" && test -n "$(NAME)" || { echo 'usage: make arch-current TOPIC="..." NAME=<tên>'; exit 2; }
	$(call ai_claude_diagram,architecture,$(NAME),current architecture of $(TOPIC))

arch-plan: ## Trước/sau một thay đổi: make arch-plan CHANGE="..." NAME=<tên>
	@test -n "$(CHANGE)" && test -n "$(NAME)" || { echo 'usage: make arch-plan CHANGE="..." NAME=<tên>'; exit 2; }
	$(call ai_claude_diagram,architecture (before/after: write $(AI_SPEC_DIR)/$(NAME)-before.json and $(AI_SPEC_DIR)/$(NAME)-after.json then run archify compare architecture into $(AI_ARCH_DIR)/$(NAME).html),$(NAME)-after,planned change: $(CHANGE))

arch-sequence: ## Sequence của một luồng: make arch-sequence TOPIC="..." NAME=<tên>
	@test -n "$(TOPIC)" && test -n "$(NAME)" || { echo 'usage: make arch-sequence TOPIC="..." NAME=<tên>'; exit 2; }
	$(call ai_claude_diagram,sequence,$(NAME),call/step order of $(TOPIC))
