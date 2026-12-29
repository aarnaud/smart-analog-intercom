################################################################################
#
# baresip
#
################################################################################

# Keep in sync with LIBRE_VERSION
BARESIP_VERSION = 4.14.0
BARESIP_SITE = $(call github,baresip,baresip,v$(BARESIP_VERSION))
BARESIP_LICENSE = BSD-3-Clause
BARESIP_LICENSE_FILES = LICENSE
BARESIP_DEPENDENCIES = host-pkgconf libre alsa-lib libsndfile opus

BARESIP_MODULES = \
	account alsa auresamp contact ctrl_tcp debug_cmd g711 ice menu \
	netroam opus sndfile stun turn uuid

BARESIP_CONF_OPTS = \
	-DSTATIC=OFF \
	-DMODULES="$(subst $(space),;,$(strip $(BARESIP_MODULES)))"

$(eval $(cmake-package))
