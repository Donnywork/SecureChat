.PHONY: build serve

build:
	hugo --cleanDestinationDir --minify --printPathWarnings --panicOnWarning

serve:
	hugo server --renderToMemory --bind 127.0.0.1 --baseURL http://localhost/ $(if $(DOCS_PORT),--port $(DOCS_PORT))
