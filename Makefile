ARCH ?= arm64
IMAGE_NAME := apeos-builder-trixie-$(ARCH)
CACHE_VOLUME := apeos-lb-cache-trixie-$(ARCH)
OUTPUT_DIR := $(CURDIR)/output

.PHONY: all builder build build-amd64 pxe-serve qa clean clean-cache shell test-qemu

all: build

builder:
	docker build --platform linux/$(ARCH) --build-arg TARGETARCH=$(ARCH) -t $(IMAGE_NAME) .

build: builder
	@mkdir -p $(OUTPUT_DIR)
	docker run --rm --privileged \
		--platform linux/$(ARCH) \
		-e ARCH=$(ARCH) \
		-v "$(CURDIR)/config:/work/config:ro" \
		-v "$(CURDIR)/scripts:/work/scripts:ro" \
		-v "$(OUTPUT_DIR):/work/output" \
		-v "$(CACHE_VOLUME):/work/cache" \
		$(IMAGE_NAME) \
		/work/scripts/build-iso.sh

build-amd64:
	$(MAKE) build ARCH=amd64

shell: builder
	docker run --rm -it --privileged \
		--platform linux/$(ARCH) \
		-e ARCH=$(ARCH) \
		-v "$(CURDIR)/config:/work/config:ro" \
		-v "$(CURDIR)/scripts:/work/scripts:ro" \
		-v "$(OUTPUT_DIR):/work/output" \
		-v "$(CACHE_VOLUME):/work/cache" \
		$(IMAGE_NAME) \
		/bin/bash

test-qemu:
	./scripts/run-qemu.sh

pxe-serve:
	./scripts/pxe-serve.sh

qa:
	./scripts/qa-test.sh

clean:
	rm -rf $(OUTPUT_DIR)

clean-cache:
	docker volume rm -f $(CACHE_VOLUME)
