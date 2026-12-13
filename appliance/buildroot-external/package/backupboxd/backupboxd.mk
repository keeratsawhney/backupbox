################################################################################
#
# backupboxd
#
################################################################################

# Built from this repository (no download): the daemon lives next to the
# Buildroot external tree. It has no third-party Go dependencies, so no vendor
# directory and no network access are needed at build time.
BACKUPBOXD_VERSION = local
BACKUPBOXD_SITE = $(BR2_EXTERNAL_BACKUPBOX_PATH)/../daemon
BACKUPBOXD_SITE_METHOD = local
BACKUPBOXD_LICENSE = GPL-3.0+
BACKUPBOXD_GOMOD = backupbox.local/appliance/daemon

BACKUPBOXD_BUILD_TARGETS = cmd/backupboxd
BACKUPBOXD_LDFLAGS = -s -w -X main.version=$(call qstrip,$(BACKUPBOXD_RELEASE))
BACKUPBOXD_RELEASE ?= dev

$(eval $(golang-package))
