################################################################################
#
# libre
#
################################################################################

# Keep in sync with BARESIP_VERSION
LIBRE_VERSION = 4.14.0
LIBRE_SITE = $(call github,baresip,re,v$(LIBRE_VERSION))
LIBRE_LICENSE = BSD-3-Clause
LIBRE_LICENSE_FILES = LICENSE
LIBRE_INSTALL_STAGING = YES
LIBRE_DEPENDENCIES = host-pkgconf openssl zlib
LIBRE_CONF_OPTS = -DLIBRE_BUILD_STATIC=OFF

$(eval $(cmake-package))
