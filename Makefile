##
# Entrypoint for the Makefile.
#
# Rules live under mk/ and are composed by mk/includes.mk.
# With no target, make prints help.
##

include mk/includes.mk

.NOT_PARALLEL:

.DEFAULT_GOAL := help
