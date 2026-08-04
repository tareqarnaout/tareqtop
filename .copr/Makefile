NAME := tareqtop
SPEC := $(NAME).spec
VERSION := $(shell awk '/^Version:/ { print $$2; exit }' $(SPEC))
ARCHIVE := $(NAME)-$(VERSION).tar.gz

.PHONY: srpm
srpm:
	@command -v go >/dev/null 2>&1 || dnf -y install golang
	@command -v git >/dev/null 2>&1 || dnf -y install git-core
	@command -v rpmbuild >/dev/null 2>&1 || dnf -y install rpm-build
	@set -eu; \
	workdir=$$(mktemp -d); \
	trap 'rm -rf "$$workdir"' EXIT; \
	git archive --format=tar --prefix="$(NAME)-$(VERSION)/" HEAD | tar -xf - -C "$$workdir"; \
	cd "$$workdir/$(NAME)-$(VERSION)"; \
	go mod vendor; \
	tar -C "$$workdir" -czf "$(outdir)/$(ARCHIVE)" "$(NAME)-$(VERSION)"; \
	rpmbuild -bs "$(SPEC)" \
		--define "_sourcedir $(outdir)" \
		--define "_srcrpmdir $(outdir)"
