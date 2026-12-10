# GNU Make loads this entry point for local commands. Desktop CI uses Makefile directly.
include Makefile

.PHONY: docs serve docs-help
docs:
	$(MAKE) -C docs build

serve:
	$(MAKE) -C docs serve

help: docs-help
docs-help:
	@printf '%s\n' 'make serve [DOCS_PORT=N]   Preview the handbook locally (default port 1313)' \
		'make docs                  Build the static handbook in docs/public/'
