################################################################################
#
# bbxd
#
################################################################################

BBXD_VERSION = local
BBXD_SITE = $(BR2_EXTERNAL_BBX_PATH)/../daemon
BBXD_SITE_METHOD = local
BBXD_LICENSE = Proprietary
BBXD_GOMOD = bbxd
# a static binary: nothing of the daemon depends on the C library of the image
BBXD_GO_ENV = CGO_ENABLED=0
BBXD_BUILD_TARGETS = cmd/bbxd
BBXD_LDFLAGS = -s -w -X main.version=$(call qstrip,$(BR2_PACKAGE_BBXD_VERSION_STRING))

$(eval $(golang-package))
